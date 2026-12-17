package handler

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

// A workspace authenticates its git remotes with one stored secret. GITLAB_TOKEN
// is that secret; the Authorization header git needs and the GitLab instance URL
// an agent calls are both derived here from that token and the workspace's own
// repository URLs, so an admin stores a token and nothing else.
//
// Both readers of the workspace credentials — the daemon's git commands and
// every agent run — go through this, so neither side has to know about GitLab.
const (
	gitLabTokenCredentialKey = "GITLAB_TOKEN"
	// gitLabAPIURLEnvKey is derived rather than stored: it is the origin the
	// workspace's repositories already name, not a secret an admin maintains.
	gitLabAPIURLEnvKey = "GITLAB_API_URL"
	// gitLabTokenUser is the username git sends alongside the token. GitLab
	// accepts any non-empty name for a personal access token used as the
	// HTTP password.
	gitLabTokenUser = "oauth2"
)

// deriveGitLabGitAuthEnv returns env plus the env-scoped git config entry that
// authenticates to the workspace's GitLab repositories with GITLAB_TOKEN, and
// GITLAB_API_URL when env does not already carry one.
//
// The header is derived only while every http(s) repository the workspace keeps
// sits on one origin: the token is a GitLab credential, and a workspace that
// mixes hosts would otherwise send it to a host no admin ever pointed it at. A
// clone that fails on authentication is recoverable; a token that left the
// instance is not.
//
// Entries already in env always win — the derived entry is appended at the next
// free index and never replaces or renumbers what an admin configured. env is
// returned untouched when nothing is derived.
func deriveGitLabGitAuthEnv(env map[string]string, repos []RepoData) map[string]string {
	token := strings.TrimSpace(env[gitLabTokenCredentialKey])
	if token == "" {
		return env
	}
	origin, ok := singleHTTPorigin(repos)
	if !ok {
		return env
	}

	out := make(map[string]string, len(env)+3)
	for k, v := range env {
		out[k] = v
	}

	added := false
	headerKey := "http." + origin + "/.extraHeader"
	if _, exists := configuredGitConfigKeys(out)[strings.ToLower(headerKey)]; !exists {
		next := nextGitConfigIndex(out)
		out[fmt.Sprintf("GIT_CONFIG_KEY_%d", next)] = headerKey
		out[fmt.Sprintf("GIT_CONFIG_VALUE_%d", next)] = "Authorization: Basic " +
			base64.StdEncoding.EncodeToString([]byte(gitLabTokenUser+":"+token))
		setGitConfigCount(out, next+1)
		added = true
	}
	if !hasEnvKey(out, gitLabAPIURLEnvKey) {
		out[gitLabAPIURLEnvKey] = origin
		added = true
	}
	if !added {
		return env
	}
	return out
}

// singleHTTPorigin returns the one origin every http(s) repository URL shares,
// and false when the workspace keeps none or spreads them over several hosts.
// SSH and local-path repositories carry no HTTP authentication, so they never
// count toward the origin.
func singleHTTPorigin(repos []RepoData) (string, bool) {
	origin := ""
	for _, repo := range repos {
		current, ok := httpOrigin(repo.URL)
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

// withWorkspaceGitAuth layers what GITLAB_TOKEN implies onto a workspace's
// credentials: the git Authorization header and the instance URL its repositories
// name. A workspace that cannot be read keeps the stored credentials untouched:
// derivation adds to what an admin configured and never hands out less.
func (h *Handler) withWorkspaceGitAuth(ctx context.Context, workspaceID pgtype.UUID, env map[string]string) map[string]string {
	if len(env) == 0 {
		return env
	}
	ws, err := h.Queries.GetWorkspace(ctx, workspaceID)
	if err != nil {
		slog.Warn("workspace git auth: workspace read failed; git runs with the stored credentials",
			"workspace_id", uuidToString(workspaceID), "error", err)
		return env
	}
	return deriveGitLabGitAuthEnv(env, parseWorkspaceRepos(ws.Repos))
}

// httpOrigin returns scheme://host for an http(s) URL, and false for anything
// git reaches over SSH or a local path — neither carries HTTP authentication.
func httpOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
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
