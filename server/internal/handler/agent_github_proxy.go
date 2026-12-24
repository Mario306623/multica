package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/repoid"
	"github.com/multica-ai/multica/server/internal/util"
)

// The GitHub counterpart of the GitLab agent proxy (agent_gitlab_proxy.go).
// A workspace may bind a project to a repository hosted on GitHub rather than
// GitLab; the submit and build-deploy flows then need the same merge-request
// operations through GitHub's REST API — compare, open a pull request, read
// one, merge one, read a branch, and force-update a ref for the revert path.
//
// The rules are the same as the GitLab proxy: only an agent run may call it,
// the server reads the repository out of the path, authenticates with that
// repository's own stored token (GitHub paths are case-insensitive, so the
// match is case-folded), forwards only allowlisted endpoints, records every
// forwarded call, and never lets the token reach the agent process.

// agentGitHubNotProxiedMessage names what the proxy does serve, so an agent
// that guessed a different endpoint can correct itself from the response alone.
const agentGitHubNotProxiedMessage = "this GitHub endpoint is not proxied; the proxy serves only " +
	"GET and POST /repos/{owner}/{repo}/pulls, " +
	"GET and PATCH /repos/{owner}/{repo}/pulls/{number}, " +
	"PUT /repos/{owner}/{repo}/pulls/{number}/merge, " +
	"GET /repos/{owner}/{repo}/compare?from=&to=, " +
	"GET /repos/{owner}/{repo}/branches/{branch} and " +
	"PATCH /repos/{owner}/{repo}/git/refs/{ref}"

const (
	agentGitHubProxyPrefix    = "/api/agent/github"
	agentGitHubReposPrefix    = "/repos/"
	agentGitHubActivityAction = "agent_github_api_call"
)

var (
	// Owner and repository names are single path segments: a raw slash would
	// end the name, and the character class is the GitLab proxy's segment set.
	agentGitHubNameSegment = regexp.MustCompile(`^[A-Za-z0-9._~%-]+$`)
	// A pull request number is digits; a ref may span several segments
	// (heads/feature/one), each a plain name.
	agentGitHubPullNumber = regexp.MustCompile(`^[0-9]+$`)
	agentGitHubRefPath    = regexp.MustCompile(`^[A-Za-z0-9._~%!$&'()*+,;=:@/-]+$`)
)

// agentGitHubRoutes is the whole surface an agent run can reach: the pull
// request and repository endpoints the submit and build-deploy instructions
// call. A path outside this list is refused instead of proxied, so a
// prompt-injected agent cannot use the workspace's token to reach anything
// else on the host. The compare route takes its refs as from/to query
// parameters, like the GitLab proxy, and is rewritten to GitHub's path form
// before forwarding (see agentGitHubComparePath). The git/refs route is the
// revert path's atomic branch reset: GitHub has no start_branch+force commit
// endpoint, so a force ref update stands in.
var agentGitHubRoutes = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodGet, regexp.MustCompile(`^/pulls$`)},
	{http.MethodPost, regexp.MustCompile(`^/pulls$`)},
	{http.MethodGet, regexp.MustCompile(`^/pulls/[0-9]+$`)},
	{http.MethodPatch, regexp.MustCompile(`^/pulls/[0-9]+$`)},
	{http.MethodPut, regexp.MustCompile(`^/pulls/[0-9]+/merge$`)},
	{http.MethodGet, regexp.MustCompile(`^/compare$`)},
	{http.MethodGet, regexp.MustCompile(`^/branches/[^/]+$`)},
	{http.MethodPatch, regexp.MustCompile(`^/git/refs/.+$`)},
}

// parseAgentGitHubPath splits an escaped request path into the decoded owner,
// the decoded repository name, and the escaped endpoint path below them. The
// owner and name stay decoded because both the identity match and the upstream
// URL treat them case-insensitively as one unit; the endpoint path stays
// escaped so it reaches GitHub in the exact form it arrived.
func parseAgentGitHubPath(escapedPath string) (owner, repoName, rest string, err error) {
	if !strings.HasPrefix(escapedPath, agentGitHubProxyPrefix+"/") {
		return "", "", "", fmt.Errorf("path must start with %s", agentGitHubProxyPrefix)
	}
	tail := strings.TrimPrefix(escapedPath, agentGitHubProxyPrefix+"/")
	if !strings.HasPrefix(tail, "repos/") {
		return "", "", "", errors.New("path must start with " + agentGitHubProxyPrefix + "/repos/{owner}/{repo}")
	}
	tail = strings.TrimPrefix(tail, "repos/")

	parts := strings.SplitN(tail, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", errors.New("the path must name an owner, a repository and an endpoint below them")
	}
	if !agentGitHubNameSegment.MatchString(parts[0]) || !agentGitHubNameSegment.MatchString(parts[1]) {
		return "", "", "", errors.New("the owner and repository must be single path segments")
	}
	owner, err = url.PathUnescape(parts[0])
	if err != nil {
		return "", "", "", errors.New("the owner is not valid percent-encoding")
	}
	repoName, err = url.PathUnescape(parts[1])
	if err != nil {
		return "", "", "", errors.New("the repository is not valid percent-encoding")
	}
	// A decoded slash would leave the repository and enter someone else's.
	if strings.ContainsRune(owner, '/') || strings.ContainsRune(repoName, '/') {
		return "", "", "", errors.New("the owner and repository must not contain slashes")
	}

	rest = ""
	if len(parts) == 3 {
		rest = "/" + parts[2]
	}
	if rest != "" && !agentGitLabSafePath.MatchString(rest) {
		return "", "", "", errors.New("the endpoint path contains characters GitHub does not accept")
	}
	decoded, err := url.PathUnescape(rest)
	if err != nil {
		return "", "", "", errors.New("the endpoint path is not valid percent-encoding")
	}
	for _, segment := range strings.Split(decoded, "/") {
		if segment == "." || segment == ".." {
			return "", "", "", errors.New("the endpoint path must not traverse directories")
		}
	}
	if strings.HasPrefix(rest, "/git/refs/") {
		ref := strings.TrimPrefix(rest, "/git/refs/")
		if !agentGitHubRefPath.MatchString(ref) || strings.Contains(ref, "//") ||
			strings.HasSuffix(ref, "/") || strings.HasPrefix(ref, "/") {
			return "", "", "", errors.New("the ref must be a plain git ref path such as heads/main")
		}
	}
	return owner, repoName, rest, nil
}

// agentGitHubRouteAllowed reports whether method and path below the repository
// are proxied at all.
func agentGitHubRouteAllowed(method, rest string) bool {
	for _, route := range agentGitHubRoutes {
		if route.method == method && route.path.MatchString(rest) {
			return true
		}
	}
	return false
}

// agentGitHubPathProxied reports whether some method is proxied for this path,
// so a caller that used the wrong verb gets that answer instead of "unknown
// endpoint".
func agentGitHubPathProxied(rest string) bool {
	for _, route := range agentGitHubRoutes {
		if route.path.MatchString(rest) {
			return true
		}
	}
	return false
}

// resolveAgentGitHubUpstream picks the one repository whose path the request's
// owner/name pair names, and the token stored for it. GitHub treats
// owner/repo casing as the same repository, so the match is case-folded where
// the GitLab proxy compares exactly.
func resolveAgentGitHubUpstream(repos []RepoData, tokens map[string]string, repoPath string) (agentGitLabUpstream, error) {
	matches := map[string]agentGitLabUpstream{}
	for _, repo := range repos {
		identity := repoid.Identity(repo.URL)
		token := strings.TrimSpace(tokens[identity])
		if identity == "" || token == "" {
			continue
		}
		origin, ok := repoid.HTTPOrigin(repo.URL)
		if !ok {
			continue
		}
		if !strings.EqualFold(agentGitLabIdentityPath(identity), repoPath) {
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

// agentGitHubUpstreamFor loads the workspace's repositories and their stored
// tokens, then resolves the one the owner/name pair names.
func (h *Handler) agentGitHubUpstreamFor(ctx context.Context, workspaceID pgtype.UUID, repoPath string) (agentGitLabUpstream, error) {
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
	return resolveAgentGitHubUpstream(repos, tokens, repoPath)
}

// agentGitHubComparePath rewrites the proxy's GitLab-shaped compare request
// (from/to as query parameters) into GitHub's path form. The remaining query
// parameters are returned re-encoded.
func agentGitHubComparePath(rawQuery string) (path string, query string, err error) {
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", "", errors.New("the query string is not valid")
	}
	from, to := q.Get("from"), q.Get("to")
	if from == "" || to == "" {
		return "", "", errors.New("compare needs both the from and to query parameters")
	}
	q.Del("from")
	q.Del("to")
	return "/compare/" + url.PathEscape(from) + "..." + url.PathEscape(to), q.Encode(), nil
}

// agentGitHubAPIBase turns a repository's web origin into GitHub's REST API
// base. The API is never served at the web origin: github.com serves it on
// the dedicated api.github.com host, and GitHub Enterprise Server mounts it
// under /api/v3 on its own host. Forwarding /repos/... to the web origin
// reaches HTML 404s, which is what an agent then reads as a missing
// repository.
func agentGitHubAPIBase(origin string) string {
	parsed, err := url.Parse(origin)
	if err != nil {
		return origin + "/api/v3"
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "github.com", "www.github.com":
		parsed.Scheme = "https"
		parsed.Host = "api.github.com"
		parsed.Path, parsed.RawQuery, parsed.RawFragment = "", "", ""
		return parsed.String()
	case "api.github.com":
		return origin
	default:
		return origin + "/api/v3"
	}
}

// AgentGitHubProxy forwards one GitHub REST call on behalf of an agent run.
//
// Only a task token may call it: the workspace comes from the token's binding,
// not from anything the caller sent, and a human session has no business
// spending a repository token through this path. The destination is never
// taken from the request: it is the origin of a repository the workspace
// itself registered, so this cannot be pointed at an address the workspace
// did not name.
func (h *Handler) AgentGitHubProxy(w http.ResponseWriter, r *http.Request) {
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

	owner, repoName, rest, err := parseAgentGitHubPath(r.URL.EscapedPath())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !agentGitHubRouteAllowed(r.Method, rest) {
		if agentGitHubPathProxied(rest) {
			writeError(w, http.StatusMethodNotAllowed, "this GitHub endpoint does not accept "+r.Method)
			return
		}
		writeError(w, http.StatusForbidden, agentGitHubNotProxiedMessage)
		return
	}

	// The logical path is what gets audited; the target path is what GitHub
	// receives. They differ only for compare, whose refs travel as query
	// parameters here and as one path segment there.
	logicalPath := agentGitHubReposPrefix + owner + "/" + repoName + rest
	targetPath := logicalPath
	query := r.URL.RawQuery
	if rest == "/compare" {
		comparePath, compareQuery, err := agentGitHubComparePath(r.URL.RawQuery)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		targetPath = agentGitHubReposPrefix + owner + "/" + repoName + comparePath
		query = compareQuery
	}

	upstream, err := h.agentGitHubUpstreamFor(r.Context(), workspaceID, owner+"/"+repoName)
	switch {
	case errors.Is(err, errAgentGitLabNoCredential):
		writeError(w, http.StatusNotFound, "this workspace stores no GitHub token for repository "+owner+"/"+repoName+
			"; an admin can add one under Settings → Repositories")
		return
	case errors.Is(err, errAgentGitLabAmbiguous):
		writeError(w, http.StatusConflict, "several repositories in this workspace share the path "+owner+"/"+repoName+
			"; the call was not forwarded because the token to use is ambiguous")
		return
	case err != nil:
		slog.Error("agent github proxy: upstream resolution failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID), "repo", owner+"/"+repoName)...)
		writeError(w, http.StatusInternalServerError, "failed to resolve the GitHub credential for this repository")
		return
	}

	// GitHub answers /repos/... only on its API host, never at the web origin.
	target := agentGitHubAPIBase(upstream.Origin) + targetPath
	if query != "" {
		target += "?" + query
	}

	body, err := readAgentGitLabBody(r.Body, agentGitLabMaxRequestBody)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "the request body is too large to proxy")
		return
	}

	// The audit row is written before the call, and a call we cannot record is
	// not made: an unrecorded use of a repository token is indistinguishable
	// from one nobody authorized.
	if err := h.auditAgentGitLabCall(r, workspaceID, agentID, upstream, r.Method, logicalPath, agentGitHubActivityAction); err != nil {
		slog.Error("agent github proxy: audit write failed; refusing to forward",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID),
				"repo_identity", upstream.Identity, "method", r.Method)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the GitHub call was not made")
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to build the GitHub request")
		return
	}
	// Only the body description travels from the caller. Every credential the
	// caller holds — its own Authorization header, its cookies, anything it
	// tried to pass as a token — is dropped, and the repository token is
	// added here. GitHub accepts a PAT as a bearer token.
	if contentType := r.Header.Get("Content-Type"); contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if accept := r.Header.Get("Accept"); accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("Authorization", "Bearer "+upstream.Token)

	resp, err := agentGitLabHTTPClient.Do(req)
	if err != nil {
		slog.Warn("agent github proxy: upstream call failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID),
				"repo_identity", upstream.Identity, "method", r.Method, "path", logicalPath)...)
		writeError(w, http.StatusBadGateway, "the GitHub request failed")
		return
	}
	defer resp.Body.Close()

	payload, err := readAgentGitLabBody(resp.Body, agentGitLabMaxResponseBody)
	if err != nil {
		slog.Warn("agent github proxy: upstream response unreadable",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(workspaceID),
				"repo_identity", upstream.Identity, "status", resp.StatusCode)...)
		writeError(w, http.StatusBadGateway, "the GitHub response could not be read")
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
		slog.Debug("agent github proxy: response write failed", "error", err)
		return
	}
	slog.Info("agent github api call",
		append(logger.RequestAttrs(r), "workspace_id", uuidToString(workspaceID), "agent_id", uuidToString(agentID),
			"repo_identity", upstream.Identity, "method", r.Method,
			"path", logicalPath, "status", resp.StatusCode)...)
}
