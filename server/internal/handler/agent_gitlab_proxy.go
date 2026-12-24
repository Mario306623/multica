package handler

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/repoid"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

// A workspace stores one git token per repository, and none of those tokens
// ever reach an agent process: deriveGitLabGitAuthEnv turns each of them into a
// git Authorization header scoped to its own repository, and GITLAB_API_URL is
// only derived while every repository shares one origin. An agent that has to
// call the GitLab REST API — create a merge request, merge one, read a branch —
// therefore has no credential and, in a workspace that mixes hosts, no base URL
// either.
//
// This proxy closes that gap without handing the token to the agent. An agent
// run calls the GitLab path it wants under /api/agent/gitlab; the server reads
// the project path out of the URL, finds the workspace repository that path
// names, authenticates with that repository's own token and forwards the call.
// The token stays in the server, the workspace is the one the task token is
// bound to, and the endpoints an agent can reach are the ones its instructions
// actually use — anything else is refused rather than proxied.

// agentGitLabNotProxiedMessage names what the proxy does serve, so an agent that
// guessed a different endpoint can correct itself from the response alone.
const agentGitLabNotProxiedMessage = "this GitLab endpoint is not proxied; the proxy serves only " +
	"GET and POST /api/v4/projects/{project}/merge_requests, " +
	"GET and PUT /api/v4/projects/{project}/merge_requests/{iid}, " +
	"PUT /api/v4/projects/{project}/merge_requests/{iid}/merge, " +
	"POST /api/v4/projects/{project}/repository/commits, " +
	"GET /api/v4/projects/{project}/repository/compare and " +
	"GET /api/v4/projects/{project}/repository/branches/{branch}"

const (
	agentGitLabProxyPrefix    = "/api/agent/gitlab"
	agentGitLabAPIPrefix      = "/api/v4/projects/"
	agentGitLabActivityAction = "agent_gitlab_api_call"

	// A merge request description or a commit message is the largest body an
	// agent sends; a compare or branch response is the largest one it reads.
	// Both are capped so a single call cannot move an unbounded amount of data
	// through the server.
	agentGitLabMaxRequestBody  = 8 << 20
	agentGitLabMaxResponseBody = 32 << 20

	// The API server sets no write timeout, so an unanswered upstream call has
	// to be bounded here rather than held open by the client.
	agentGitLabUpstreamTimeout       = 60 * time.Second
	agentGitLabResponseHeaderTimeout = 30 * time.Second
)

var (
	// A project segment is one URL-encoded path: the slashes of a namespaced
	// project travel as %2F, so the segment itself must not carry a raw one.
	agentGitLabProjectSegment = regexp.MustCompile(`^[A-Za-z0-9._~%-]+$`)
	// Everything below the project must be a plain path. Query and fragment
	// characters belong to the request's own query string, which is forwarded
	// separately, and a backslash or a control character has no business in a
	// GitLab path.
	agentGitLabSafePath = regexp.MustCompile(`^[A-Za-z0-9._~%!$&'()*+,;=:@/-]+$`)
)

// agentGitLabRoutes is the whole surface an agent run can reach: the merge
// request and repository endpoints the submit and build-deploy instructions
// call. A path outside this list is refused instead of proxied, so a
// prompt-injected agent cannot use the workspace's token to read or write
// anything else on the GitLab instance.
var agentGitLabRoutes = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodGet, regexp.MustCompile(`^/merge_requests$`)},
	{http.MethodPost, regexp.MustCompile(`^/merge_requests$`)},
	{http.MethodGet, regexp.MustCompile(`^/merge_requests/[0-9]+$`)},
	{http.MethodPut, regexp.MustCompile(`^/merge_requests/[0-9]+$`)},
	{http.MethodPut, regexp.MustCompile(`^/merge_requests/[0-9]+/merge$`)},
	{http.MethodPost, regexp.MustCompile(`^/repository/commits$`)},
	{http.MethodGet, regexp.MustCompile(`^/repository/compare$`)},
	{http.MethodGet, regexp.MustCompile(`^/repository/branches/[^/]+$`)},
}

// agentGitLabHTTPClient talks to the workspace's GitLab instance. Certificate
// verification is skipped for the same reason fixedGitEnv disables it for git:
// the instances workspaces point at are internal servers with a self-signed
// certificate.
//
// The destination is never taken from the request. It is the origin of a
// repository the workspace itself registered (see resolveAgentGitLabUpstream),
// so this client cannot be pointed at an address the workspace did not name, and
// redirects are not followed — following one would replay the token to whatever
// host the redirect named, and a redirect target is not on the allowlist anyway.
var agentGitLabHTTPClient = &http.Client{
	Timeout: agentGitLabUpstreamTimeout,
	Transport: &http.Transport{
		ResponseHeaderTimeout: agentGitLabResponseHeaderTimeout,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var (
	errAgentGitLabNoCredential = errors.New("no stored credential for this GitLab project")
	errAgentGitLabAmbiguous    = errors.New("several repositories share this GitLab project path")
)

// agentGitLabUpstream is the instance and token one proxied call is
// authenticated with.
type agentGitLabUpstream struct {
	Origin   string
	Token    string
	Identity string
}

// parseAgentGitLabPath splits an escaped request path into the raw project
// segment and the raw path below it. Both stay escaped: the project segment is
// re-encoded into the upstream URL as it arrived, so a namespaced project keeps
// its %2F, and the path below it is matched against the allowlist in the exact
// form it will be sent.
func parseAgentGitLabPath(escapedPath string) (projectSegment, rest string, err error) {
	if !strings.HasPrefix(escapedPath, agentGitLabProxyPrefix+"/") {
		return "", "", fmt.Errorf("path must start with %s", agentGitLabProxyPrefix)
	}
	tail := strings.TrimPrefix(escapedPath, agentGitLabProxyPrefix)
	if !strings.HasPrefix(tail, agentGitLabAPIPrefix) {
		return "", "", fmt.Errorf("path must start with %s%s", agentGitLabProxyPrefix, agentGitLabAPIPrefix)
	}
	tail = strings.TrimPrefix(tail, agentGitLabAPIPrefix)

	slash := strings.IndexByte(tail, '/')
	if slash <= 0 {
		return "", "", errors.New("path must name a GitLab project and an endpoint below it")
	}
	projectSegment, rest = tail[:slash], tail[slash:]
	if !agentGitLabProjectSegment.MatchString(projectSegment) {
		return "", "", errors.New("the project must be one URL-encoded path segment")
	}
	if !agentGitLabSafePath.MatchString(rest) {
		return "", "", errors.New("the endpoint path contains characters GitLab does not accept")
	}
	// An encoded traversal would let a call leave the project it names once the
	// upstream server normalizes the path, so the decoded segments are checked
	// rather than the raw ones.
	decoded, err := url.PathUnescape(rest)
	if err != nil {
		return "", "", errors.New("the endpoint path is not valid percent-encoding")
	}
	for _, segment := range strings.Split(decoded, "/") {
		if segment == "." || segment == ".." {
			return "", "", errors.New("the endpoint path must not traverse directories")
		}
	}
	return projectSegment, rest, nil
}

// agentGitLabRouteAllowed reports whether method and path below the project are
// proxied at all.
func agentGitLabRouteAllowed(method, rest string) bool {
	for _, route := range agentGitLabRoutes {
		if route.method == method && route.path.MatchString(rest) {
			return true
		}
	}
	return false
}

// agentGitLabPathProxied reports whether some method is proxied for this path,
// so a caller that used the wrong verb gets that answer instead of "unknown
// endpoint".
func agentGitLabPathProxied(rest string) bool {
	for _, route := range agentGitLabRoutes {
		if route.path.MatchString(rest) {
			return true
		}
	}
	return false
}

// agentGitLabIdentityPath returns the repository path inside a repoid identity,
// which is the lower-cased host, a slash, and then the path as the workspace
// registered it.
func agentGitLabIdentityPath(identity string) string {
	if slash := strings.IndexByte(identity, '/'); slash >= 0 {
		return identity[slash+1:]
	}
	return ""
}

// resolveAgentGitLabUpstream picks the one repository whose path the request's
// project names, and the token stored for it.
//
// The match is on the project path alone, because that is all a GitLab API path
// carries; the instance follows from the repository the workspace registered.
// A path no repository of the workspace names has no credential to use, and a
// path two repositories on different instances share is ambiguous rather than
// resolved by guessing — sending a token to the wrong host is worse than
// refusing the call.
func resolveAgentGitLabUpstream(repos []RepoData, tokens map[string]string, projectPath string) (agentGitLabUpstream, error) {
	matches := map[string]agentGitLabUpstream{}
	for _, repo := range repos {
		identity := repoid.Identity(repo.URL)
		token := strings.TrimSpace(tokens[identity])
		if identity == "" || token == "" {
			continue
		}
		origin, ok := repoid.HTTPOrigin(repo.URL)
		if !ok {
			// An SSH or local-path repository carries no HTTP authentication, so
			// there is no REST API to call for it.
			continue
		}
		if agentGitLabIdentityPath(identity) != projectPath {
			continue
		}
		matches[identity] = agentGitLabUpstream{Origin: origin, Token: token, Identity: identity}
	}

	switch len(matches) {
	case 0:
		return agentGitLabUpstream{}, errAgentGitLabNoCredential
	case 1:
		for _, upstream := range matches {
			return upstream, nil
		}
	}
	return agentGitLabUpstream{}, errAgentGitLabAmbiguous
}

// agentGitLabUpstreamFor loads the workspace's repositories and their stored
// tokens, then resolves the one the project path names.
func (h *Handler) agentGitLabUpstreamFor(ctx context.Context, workspaceID pgtype.UUID, projectPath string) (agentGitLabUpstream, error) {
	repos, err := h.workspaceGitAuthRepos(ctx, workspaceID)
	if err != nil {
		return agentGitLabUpstream{}, fmt.Errorf("read workspace repositories: %w", err)
	}
	rows, err := h.Queries.ListWorkspaceRepoCredentials(ctx, workspaceID)
	if err != nil {
		return agentGitLabUpstream{}, fmt.Errorf("read repository credentials: %w", err)
	}
	tokens, err := h.openWorkspaceRepoCredentials(rows)
	if err != nil {
		return agentGitLabUpstream{}, fmt.Errorf("open repository credentials: %w", err)
	}
	return resolveAgentGitLabUpstream(repos, tokens, projectPath)
}

// AgentGitLabProxy forwards one GitLab REST call on behalf of an agent run.
//
// Only a task token may call it: the workspace comes from the token's binding,
// not from anything the caller sent, and a human session has no business
// spending a repository token through this path.
func (h *Handler) AgentGitLabProxy(w http.ResponseWriter, r *http.Request) {
	if !isTaskTokenRequest(r) {
		writeError(w, http.StatusForbidden, "this endpoint serves agent runs only")
		return
	}
	workspaceID, err := util.ParseUUID(r.Header.Get("X-Workspace-ID"))
	if err != nil {
		writeError(w, http.StatusForbidden, "this endpoint serves agent runs only")
		return
	}
	agentID, err := util.ParseUUID(r.Header.Get("X-Agent-ID"))
	if err != nil {
		writeError(w, http.StatusForbidden, "this endpoint serves agent runs only")
		return
	}

	projectSegment, rest, err := parseAgentGitLabPath(r.URL.EscapedPath())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !agentGitLabRouteAllowed(r.Method, rest) {
		if agentGitLabPathProxied(rest) {
			writeError(w, http.StatusMethodNotAllowed, "this GitLab endpoint does not accept "+r.Method)
			return
		}
		writeError(w, http.StatusForbidden, agentGitLabNotProxiedMessage)
		return
	}
	projectPath, err := url.PathUnescape(projectSegment)
	if err != nil {
		writeError(w, http.StatusBadRequest, "the project is not valid percent-encoding")
		return
	}

	upstream, err := h.agentGitLabUpstreamFor(r.Context(), workspaceID, projectPath)
	switch {
	case errors.Is(err, errAgentGitLabNoCredential):
		writeError(w, http.StatusNotFound, "this workspace stores no GitLab credential for project "+projectPath+
			"; an admin can add one under Settings → Repositories")
		return
	case errors.Is(err, errAgentGitLabAmbiguous):
		writeError(w, http.StatusConflict, "several repositories in this workspace share the project path "+projectPath+
			"; the call was not forwarded because the token to use is ambiguous")
		return
	case err != nil:
		slog.Error("agent gitlab proxy: upstream resolution failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID), "project", projectPath)...)
		writeError(w, http.StatusInternalServerError, "failed to resolve the GitLab credential for this project")
		return
	}

	target := upstream.Origin + agentGitLabAPIPrefix + projectSegment + rest
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	body, err := readAgentGitLabBody(r.Body, agentGitLabMaxRequestBody)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "the request body is too large to proxy")
		return
	}

	// The audit row is written before the call, and a call we cannot record is
	// not made: an unrecorded use of a repository token is indistinguishable
	// from one nobody authorized.
	if err := h.auditAgentGitLabCall(r, workspaceID, agentID, upstream, r.Method, agentGitLabAPIPrefix+projectPath+rest, agentGitLabActivityAction); err != nil {
		slog.Error("agent gitlab proxy: audit write failed; refusing to forward",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID),
				"repo_identity", upstream.Identity, "method", r.Method)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the GitLab call was not made")
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to build the GitLab request")
		return
	}
	// Only the body description travels from the caller. Every credential the
	// caller holds — its own Authorization header, its cookies, anything it
	// tried to pass as a GitLab token — is dropped, and the repository token is
	// added here.
	if contentType := r.Header.Get("Content-Type"); contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if accept := r.Header.Get("Accept"); accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("PRIVATE-TOKEN", upstream.Token)

	resp, err := agentGitLabHTTPClient.Do(req)
	if err != nil {
		slog.Warn("agent gitlab proxy: upstream call failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID),
				"repo_identity", upstream.Identity, "method", r.Method, "path", agentGitLabAPIPrefix+projectPath+rest)...)
		writeError(w, http.StatusBadGateway, "the GitLab request failed")
		return
	}
	defer resp.Body.Close()

	payload, err := readAgentGitLabBody(resp.Body, agentGitLabMaxResponseBody)
	if err != nil {
		slog.Warn("agent gitlab proxy: upstream response unreadable",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID),
				"repo_identity", upstream.Identity, "status", resp.StatusCode)...)
		writeError(w, http.StatusBadGateway, "the GitLab response could not be read")
		return
	}

	if contentType := resp.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if len(payload) > 0 {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	}
	w.WriteHeader(resp.StatusCode)
	if _, err := w.Write(payload); err != nil {
		slog.Debug("agent gitlab proxy: response write failed", "error", err)
		return
	}
	slog.Info("agent gitlab api call",
		append(logger.RequestAttrs(r), "workspace_id", uuidToString(workspaceID), "agent_id", uuidToString(agentID),
			"repo_identity", upstream.Identity, "method", r.Method,
			"path", agentGitLabAPIPrefix+projectPath+rest, "status", resp.StatusCode)...)
}

// readAgentGitLabBody reads at most limit bytes and reports an error rather
// than a truncated body when the stream carries more.
func readAgentGitLabBody(body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("body exceeds %d bytes", limit)
	}
	return data, nil
}

// auditAgentGitLabCall records which agent spent which repository's token on
// which VCS endpoint. The details name the repository and the endpoint, and
// never the token. The action separates the GitLab and GitHub proxies in the
// audit log.
func (h *Handler) auditAgentGitLabCall(r *http.Request, workspaceID, agentID pgtype.UUID, upstream agentGitLabUpstream, method, path, action string) error {
	details, err := json.Marshal(map[string]any{
		"workspace_id":  uuidToString(workspaceID),
		"agent_id":      uuidToString(agentID),
		"task_id":       r.Header.Get("X-Task-ID"),
		"repo_identity": upstream.Identity,
		"upstream":      upstream.Origin,
		"method":        method,
		"path":          path,
	})
	if err != nil {
		return err
	}
	_, err = h.Queries.CreateActivity(r.Context(), db.CreateActivityParams{
		ID:          dbid.NewV7(),
		WorkspaceID: workspaceID,
		IssueID:     pgtype.UUID{}, // an API call is not tied to an issue
		ActorType:   pgtype.Text{String: "agent", Valid: true},
		ActorID:     agentID,
		Action:      action,
		Details:     details,
	})
	return err
}
