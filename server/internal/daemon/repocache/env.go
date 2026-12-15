package repocache

import (
	"context"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type gitEnvContextKey struct{}

// WithGitEnv returns a context carrying extra environment variables that must
// reach every git subprocess started from it. The daemon uses it to hand the
// workspace's credentials to the repo cache without touching the daemon's own
// process environment, so a credential never leaks into unrelated children and
// never has to be written to disk.
//
// The map is copied: callers may reuse or mutate theirs afterwards.
func WithGitEnv(ctx context.Context, env map[string]string) context.Context {
	if ctx == nil || len(env) == 0 {
		return ctx
	}
	copied := make(map[string]string, len(env))
	for k, v := range env {
		copied[k] = v
	}
	return context.WithValue(ctx, gitEnvContextKey{}, copied)
}

// gitEnvFrom returns the workspace credential overrides carried by ctx, or nil
// when the caller did not attach any.
func gitEnvFrom(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	env, _ := ctx.Value(gitEnvContextKey{}).(map[string]string)
	return env
}

// gitEnvWith returns an environment for git subprocesses that contact remotes.
// It passes the full daemon environment so credential helpers (e.g. gh) can
// locate their config, and disables TTY prompting so auth failures produce
// clear errors instead of blocking on a non-existent terminal.
//
// overrides are the workspace credentials: they replace a daemon environment
// entry of the same name (case-insensitively on Windows, where the environment
// block is) and are appended when the daemon has none. The daemon-owned
// entries appended below are written last, so a credential can never disable
// GIT_TERMINAL_PROMPT / GCM_INTERACTIVE or the safe.directory entry.
//
// GIT_TERMINAL_PROMPT=0 does not stop GUI credential helpers: on Windows the
// Git Credential Manager (credential.helper=manager) opens a login window —
// for GitLab hosts a browser OAuth page — for every clone/fetch that has no
// stored credential. Startup runs one sync goroutine per workspace in
// parallel, so a first open on a fresh machine sprayed dozens of GCM dialogs
// at once. GCM_INTERACTIVE=never keeps stored-credential lookup working but
// makes GCM fail fast instead of prompting, so background sync reports a
// clear error and the user authenticates deliberately once; the next sync
// cycle picks up the stored credential automatically.
//
// safe.directory=* is set via GIT_CONFIG_* env vars so git trusts all
// directories regardless of ownership. The daemon manages its own bare
// caches and worktrees, so the ownership check adds no security value
// and breaks CI environments where the runner UID differs from the
// directory owner.
func gitEnvWith(overrides map[string]string) []string {
	base := os.Environ()
	if len(overrides) > 0 {
		base = overrideEnv(base, overrides)
	}

	// Find the existing GIT_CONFIG_COUNT so we append at the next index
	// rather than overwriting any env-scoped git config (auth, URL
	// rewrites, extra headers, etc.).
	existing := 0
	for _, e := range base {
		if strings.HasPrefix(e, "GIT_CONFIG_COUNT=") {
			if n, err := strconv.Atoi(strings.TrimPrefix(e, "GIT_CONFIG_COUNT=")); err == nil {
				existing = n
			}
		}
	}

	idx := strconv.Itoa(existing)
	return append(base,
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
		"GIT_CONFIG_COUNT="+strconv.Itoa(existing+1),
		"GIT_CONFIG_KEY_"+idx+"=safe.directory",
		"GIT_CONFIG_VALUE_"+idx+"=*",
	)
}

// overrideEnv returns base with every key in overrides applied: an existing
// entry of the same name is replaced in place, a missing one is appended in
// sorted order so the result is deterministic.
func overrideEnv(base []string, overrides map[string]string) []string {
	byNormalizedKey := make(map[string]string, len(overrides))
	for k := range overrides {
		byNormalizedKey[normalizeEnvKey(k)] = k
	}

	out := make([]string, 0, len(base)+len(overrides))
	applied := make(map[string]bool, len(overrides))
	for _, entry := range base {
		key, _, ok := strings.Cut(entry, "=")
		if ok {
			if overrideKey, found := byNormalizedKey[normalizeEnvKey(key)]; found {
				out = append(out, overrideKey+"="+overrides[overrideKey])
				applied[overrideKey] = true
				continue
			}
		}
		out = append(out, entry)
	}

	remaining := make([]string, 0, len(overrides))
	for k := range overrides {
		if !applied[k] {
			remaining = append(remaining, k)
		}
	}
	sort.Strings(remaining)
	for _, k := range remaining {
		out = append(out, k+"="+overrides[k])
	}
	return out
}

// normalizeEnvKey folds a variable name the way the platform's environment
// block does: Windows treats names case-insensitively, everything else does
// not.
func normalizeEnvKey(key string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(key)
	}
	return key
}
