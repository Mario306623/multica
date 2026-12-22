package handler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/issueworkflow"
	"github.com/multica-ai/multica/server/internal/repoid"
)

// A workspace authenticates each of its git remotes with the credential an admin
// stored for that one repository. The Authorization header git needs for a
// repository is derived here from that repository's token and its own URL, so an
// admin stores a token per repository and nothing else.
//
// Both readers of the credentials — the daemon's git commands and every agent
// run — go through this, so neither side has to know about GitLab.
const (
	// gitLabAPIURLEnvKey is derived rather than stored: it is the origin the
	// workspace's repositories already name, not a secret an admin maintains.
	gitLabAPIURLEnvKey = "GITLAB_API_URL"
	// gitLabTokenUser is the username git sends alongside the token. GitLab
	// accepts any non-empty name for an access token used as the HTTP password.
	gitLabTokenUser = "oauth2"
	// gitLabTokenCredentialKey is the workspace-wide credential this replaced. It
	// no longer authenticates any repository; a workspace still storing one has
	// not run the per-repository migration yet.
	gitLabTokenCredentialKey = issueworkflow.RetiredGitLabTokenKey
)

// fixedGitEnv are the git settings a workspace no longer configures. The
// instance workspaces talk to is an internal GitLab with a self-signed
// certificate, and a git command that prompts for credentials blocks a headless
// daemon until something kills it. None of it varies per environment, so the
// server injects it for every workspace — including one that stores no
// credential at all — and replaces a stored value of the same name.
//
// Skipping certificate verification is what an internal self-signed instance
// requires; a workspace that later points at a public GitLab has to change this
// table rather than a credential.
var fixedGitEnv = map[string]string{
	"GITLAB_SSL_VERIFY":   "false",
	"GIT_SSL_NO_VERIFY":   "true",
	"GIT_TERMINAL_PROMPT": "0",
}

// deriveGitLabGitAuthEnv returns env plus the fixed git settings every workspace
// gets, and one env-scoped git config entry per repository that has a stored
// credential.
//
// A header is scoped to the repository's own URL rather than to its origin: a
// workspace whose repositories sit in different GitLab groups stores a different
// token for each, and git resolves http.<url>.* by longest URL prefix, so an
// exact repository URL wins over a shorter one while a repository nobody stored
// a token for stays unauthenticated. A repository git reaches over SSH or a
// local path gets no entry, because neither carries HTTP authentication.
//
// GITLAB_API_URL is still derived only while every http(s) repository shares one
// origin: it names one instance, and a workspace that mixes hosts has no single
// answer to give an agent.
//
// Git config entries already in env always win — a derived entry is appended at
// the next free index and never replaces or renumbers what an admin configured.
// env itself is never modified.
func deriveGitLabGitAuthEnv(env map[string]string, repos []RepoData, tokens map[string]string) map[string]string {
	out := make(map[string]string, len(env)+len(fixedGitEnv)+2*len(tokens)+2)
	for k, v := range env {
		out[k] = v
	}
	setFixedGitEnv(out)

	configured := configuredGitConfigKeys(out)
	for _, repo := range repos {
		identity := repoid.Identity(repo.URL)
		token := strings.TrimSpace(tokens[identity])
		if identity == "" || token == "" {
			continue
		}
		scope, ok := gitConfigURL(repo.URL)
		if !ok {
			continue
		}
		headerKey := "http." + scope + "/.extraHeader"
		if _, exists := configured[strings.ToLower(headerKey)]; exists {
			continue
		}
		next := nextGitConfigIndex(out)
		out[fmt.Sprintf("GIT_CONFIG_KEY_%d", next)] = headerKey
		out[fmt.Sprintf("GIT_CONFIG_VALUE_%d", next)] = "Authorization: Basic " +
			base64.StdEncoding.EncodeToString([]byte(gitLabTokenUser+":"+token))
		setGitConfigCount(out, next+1)
		configured[strings.ToLower(headerKey)] = struct{}{}
	}

	if !hasEnvKey(env, gitLabAPIURLEnvKey) {
		if origin, ok := singleHTTPorigin(repos); ok {
			out[gitLabAPIURLEnvKey] = origin
		}
	}
	return out
}

// gitConfigURL returns the URL to scope one repository's credential to, and
// false for a repository git reaches over SSH or a local path: neither carries
// HTTP authentication, so a stored token has nothing to apply to.
//
// The URL is kept as the workspace registered it, minus trailing slashes, so the
// derived key matches the remote git actually talks to. Only the scheme decides
// whether an entry is derived at all.
func gitConfigURL(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	return strings.TrimRight(value, "/"), true
}

// setFixedGitEnv writes the fixed settings into env, dropping any other spelling
// of the same name first: a stored lower-case variant would otherwise survive
// beside the fixed one, and a platform that folds environment names
// case-insensitively would pick between the two.
func setFixedGitEnv(env map[string]string) {
	for name, value := range fixedGitEnv {
		for existing := range env {
			if strings.EqualFold(existing, name) {
				delete(env, existing)
			}
		}
		env[name] = value
	}
}

// singleHTTPorigin returns the one origin every http(s) repository URL shares,
// and false when the workspace keeps none or spreads them over several hosts.
// SSH and local-path repositories carry no HTTP authentication, so they never
// count toward the origin.
func singleHTTPorigin(repos []RepoData) (string, bool) {
	origin := ""
	for _, repo := range repos {
		current, ok := repoid.HTTPOrigin(repo.URL)
		if !ok {
			continue
		}
		if origin == "" {
			origin = current
			continue
		}
		if current != origin {
			return "", false
		}
	}
	return origin, origin != ""
}

// hasEnvKey reports whether env already carries the variable, matched the way
// the platform's environment block treats it: Windows folds case, so a
// lower-case spelling still occupies the name.
func hasEnvKey(env map[string]string, key string) bool {
	for name := range env {
		if strings.EqualFold(name, key) {
			return true
		}
	}
	return false
}

// withWorkspaceGitAuth layers what every workspace needs onto its credentials:
// the fixed git settings, and one git Authorization header per repository that
// has a stored credential.
//
// A workspace whose repositories cannot be read still gets the fixed settings;
// only the derivation is skipped. A credential list that cannot be read at all
// is tolerated the same way the workspace credential list is — a transient
// failure must not strip authentication from a run — while a stored value that
// cannot be opened is returned as an error, because a run launched with half of
// its repository credentials authenticates against a state no admin configured.
func (h *Handler) withWorkspaceGitAuth(ctx context.Context, workspaceID pgtype.UUID, env map[string]string) (map[string]string, error) {
	repos, err := h.workspaceGitAuthRepos(ctx, workspaceID)
	if err != nil {
		slog.Warn("workspace git auth: repository read failed; git runs with the stored credentials",
			"workspace_id", uuidToString(workspaceID), "error", err)
		repos = nil
	}

	tokens := map[string]string{}
	if rows, listErr := h.Queries.ListWorkspaceRepoCredentials(ctx, workspaceID); listErr != nil {
		slog.Warn("workspace git auth: repository credential read failed; git runs without them",
			"workspace_id", uuidToString(workspaceID), "error", listErr)
	} else if opened, openErr := h.openWorkspaceRepoCredentials(rows); openErr != nil {
		return nil, openErr
	} else {
		tokens = opened
	}

	if strings.TrimSpace(env[gitLabTokenCredentialKey]) != "" {
		slog.Warn("workspace git auth: the workspace still stores GITLAB_TOKEN, which no longer authenticates any repository; run `agent_secrets migrate-repo-credentials`, or store a token per repository in Settings when the migration leaves this workspace alone",
			"workspace_id", uuidToString(workspaceID))
	}
	return deriveGitLabGitAuthEnv(env, repos, tokens), nil
}

// workspaceGitAuthRepos returns every repository the workspace can check out:
// the workspace repository list plus every github_repo resource any project in
// it binds. A project-bound repository is absent from the workspace list, but
// the daemon clones it all the same, so leaving it out would leave it without a
// credential.
func (h *Handler) workspaceGitAuthRepos(ctx context.Context, workspaceID pgtype.UUID) ([]RepoData, error) {
	ws, err := h.Queries.GetWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("get workspace: %w", err)
	}
	repos := parseWorkspaceRepos(ws.Repos)

	refs, err := h.Queries.ListWorkspaceRepoResourceRefs(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace repo resources: %w", err)
	}
	for _, ref := range refs {
		var payload githubRepoRef
		if json.Unmarshal(ref, &payload) != nil {
			continue
		}
		if repoURL := strings.TrimSpace(payload.URL); repoURL != "" {
			repos = append(repos, RepoData{URL: repoURL})
		}
	}
	return repos, nil
}

// nextGitConfigIndex returns the first GIT_CONFIG_* index no entry claims: one
// past the highest KEY_n present, or GIT_CONFIG_COUNT when that is larger.
func nextGitConfigIndex(env map[string]string) int {
	next := gitConfigCount(env)
	for name := range env {
		if idx, ok := gitConfigEntryIndex(name, "GIT_CONFIG_KEY_"); ok && idx+1 > next {
			next = idx + 1
		}
	}
	return next
}

// configuredGitConfigKeys collects the git config keys env already sets, folded
// to lower case because git treats config names case-insensitively.
func configuredGitConfigKeys(env map[string]string) map[string]struct{} {
	keys := make(map[string]struct{}, len(env))
	for name, value := range env {
		if _, ok := gitConfigEntryIndex(name, "GIT_CONFIG_KEY_"); ok {
			keys[strings.ToLower(strings.TrimSpace(value))] = struct{}{}
		}
	}
	return keys
}

// gitConfigEntryIndex returns the numeric suffix of an env-scoped git config
// variable. The name is matched the way the platform's environment block treats
// it: Windows folds case, so a lower-case entry still occupies its index.
func gitConfigEntryIndex(name, prefix string) (int, bool) {
	if len(name) <= len(prefix) || !strings.EqualFold(name[:len(prefix)], prefix) {
		return 0, false
	}
	idx, err := strconv.Atoi(name[len(prefix):])
	if err != nil || idx < 0 {
		return 0, false
	}
	return idx, true
}

// gitConfigCount returns GIT_CONFIG_COUNT as stored, or 0 when it is absent or
// not a number.
func gitConfigCount(env map[string]string) int {
	for name, value := range env {
		if !strings.EqualFold(name, "GIT_CONFIG_COUNT") {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

// setGitConfigCount writes the count under one canonical name, dropping any
// case variant so a single environment block never carries two counts.
func setGitConfigCount(env map[string]string, count int) {
	for name := range env {
		if strings.EqualFold(name, "GIT_CONFIG_COUNT") {
			delete(env, name)
		}
	}
	env["GIT_CONFIG_COUNT"] = strconv.Itoa(count)
}
