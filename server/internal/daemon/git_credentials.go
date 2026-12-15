package daemon

import (
	"context"
	"log/slog"
	"time"
)

// workspaceGitEnvTTL bounds how stale the daemon's copy of a workspace's
// credentials may be. Credentials change rarely, and a stale value only costs
// one failed clone/fetch until the next refresh, whereas fetching on every git
// operation would put a control-plane round trip in front of every checkout.
const workspaceGitEnvTTL = 5 * time.Minute

// workspaceGitEnvFetchTimeout bounds a single credential fetch so a slow or
// hung server cannot stall a repo sync behind it.
const workspaceGitEnvFetchTimeout = 15 * time.Second

type workspaceGitEnvEntry struct {
	env       map[string]string
	fetchedAt time.Time
}

// workspaceGitEnv returns the workspace's credentials as environment overrides
// for the git subprocesses the repo cache starts, fetching them from the server
// at most once per workspaceGitEnvTTL.
//
// A failed fetch reuses the last known set: a transient error must not strip a
// credential from a clone that was already authorized with it. With nothing
// cached the daemon runs without credentials, which is exactly what it did
// before workspace credentials existed.
//
// The returned map is shared and must not be mutated; repocache.WithGitEnv
// copies what it needs.
func (d *Daemon) workspaceGitEnv(ctx context.Context, workspaceID string) map[string]string {
	if d == nil || d.client == nil || workspaceID == "" {
		return nil
	}
	logger := d.logger
	if logger == nil {
		logger = slog.Default()
	}

	now := time.Now()
	d.gitEnvMu.Lock()
	entry, cached := d.gitEnvCache[workspaceID]
	d.gitEnvMu.Unlock()
	if cached && now.Sub(entry.fetchedAt) < workspaceGitEnvTTL {
		return entry.env
	}

	fetchCtx, cancel := context.WithTimeout(ctx, workspaceGitEnvFetchTimeout)
	defer cancel()
	resp, err := d.client.GetWorkspaceCredentials(fetchCtx, workspaceID)
	if err != nil {
		logger.Warn("workspace credentials fetch failed; git runs with the last known set",
			"workspace_id", workspaceID, "error", err)
		return entry.env
	}

	var env map[string]string
	if resp != nil && len(resp.Credentials) > 0 {
		env = resp.Credentials
	}
	d.gitEnvMu.Lock()
	if d.gitEnvCache == nil {
		d.gitEnvCache = make(map[string]workspaceGitEnvEntry)
	}
	d.gitEnvCache[workspaceID] = workspaceGitEnvEntry{env: env, fetchedAt: now}
	d.gitEnvMu.Unlock()
	return env
}
