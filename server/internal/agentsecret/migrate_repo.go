package agentsecret

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/issueworkflow"
	"github.com/multica-ai/multica/server/internal/repoid"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// repoCredentialPlaceholder is what a sealed repository credential leaves in the
// plaintext column, so a reader that cannot open it sees "no credential" instead
// of ciphertext.
var repoCredentialPlaceholder = []byte("")

// RepoCredentialMigrationReport counts what one migration run did. It never
// carries a value.
type RepoCredentialMigrationReport struct {
	// DryRun reports that nothing was written; the counts below are what a real
	// run would do.
	DryRun bool
	// Workspaces is how many still stored the retired workspace credential.
	Workspaces int
	// Migrated is how many had it moved onto their repositories and the
	// workspace row deleted.
	Migrated int
	// Repositories is how many repository credentials were written.
	Repositories int
	// RepositoriesLeftBehind counts the repositories that keep no credential
	// after the move, because the retired token never authenticated them: an SSH
	// or local-path repository carries no HTTP authentication, and a workspace
	// whose repositories span several http origins authenticated none of them.
	RepositoriesLeftBehind int
	// Skipped is how many were left exactly as they were: a workspace that keeps
	// no repository has nowhere to move the token to, an empty value is not a
	// credential, and a workspace the retired token never authenticated keeps
	// its row rather than guess which host the token belongs to.
	Skipped int
	// Failed is how many were left exactly as they were because a read, a seal
	// or a write failed.
	Failed int
}

// MigrateWorkspaceRepoCredentials moves every workspace's stored GITLAB_TOKEN
// onto the repositories that token authenticated, then deletes the workspace
// row.
//
// A workspace credential cannot simply be copied into the per-repository table:
// the field name is bound into the ciphertext, so the value is opened under the
// workspace credential field and sealed again under the repository credential
// field.
//
// The token only goes where the retired derivation would have sent it — the
// repositories of the one http origin the workspace shared — so a token is
// never written for a host it never authenticated. A workspace that spreads its
// repositories over several origins authenticated none of them before, so it is
// left exactly as it was and reported as skipped: an admin stores a token per
// repository instead of having one guessed for them.
//
// The order is what makes a rerun safe. Every repository is written first, and
// the workspace row is deleted only after all of them succeeded, so an
// interrupted run leaves the source intact and the next run finishes the job.
// A repository that already has a credential is never overwritten: an admin who
// rotated one token before running this keeps it.
//
// Nothing here prints a value.
func MigrateWorkspaceRepoCredentials(ctx context.Context, q *db.Queries, codec *Codec, dryRun bool) (RepoCredentialMigrationReport, error) {
	report := RepoCredentialMigrationReport{DryRun: dryRun}
	rows, err := q.ListWorkspaceCredentialSecretsForKey(ctx, issueworkflow.RetiredGitLabTokenKey)
	if err != nil {
		return report, fmt.Errorf("list workspace credentials: %w", err)
	}

	for _, row := range rows {
		report.Workspaces++
		workspaceID := row.WorkspaceID
		logAttrs := []any{"workspace_id", util.UUIDToString(workspaceID)}

		token, err := codec.Read(FieldWorkspaceCredentialValue, workspaceID, []byte(row.Value), row.ValueSealed)
		if err != nil {
			report.Failed++
			slog.Error("agent_secrets migrate-repo-credentials: cannot open the stored token; the workspace is left unchanged",
				append(logAttrs, "error", err)...)
			continue
		}
		if len(token) == 0 {
			report.Skipped++
			slog.Warn("agent_secrets migrate-repo-credentials: the stored value is empty; there is nothing to move",
				logAttrs...)
			continue
		}

		urls, err := workspaceRepoURLs(ctx, q, workspaceID)
		if err != nil {
			report.Failed++
			slog.Error("agent_secrets migrate-repo-credentials: cannot read the workspace's repositories; the workspace is left unchanged",
				append(logAttrs, "error", err)...)
			continue
		}
		identities, leftBehind := migratableIdentities(urls)
		report.RepositoriesLeftBehind += leftBehind
		if len(identities) == 0 {
			report.Skipped++
			slog.Warn("agent_secrets migrate-repo-credentials: the retired token authenticated none of this workspace's repositories; the token stays where it is — store a token per repository in Settings",
				append(logAttrs, "repositories_left_behind", leftBehind)...)
			continue
		}
		if leftBehind > 0 {
			slog.Warn("agent_secrets migrate-repo-credentials: some repositories were never authenticated by the retired token and keep no credential",
				append(logAttrs, "repositories_left_behind", leftBehind)...)
		}

		if dryRun {
			report.Migrated++
			report.Repositories += len(identities)
			continue
		}

		written, err := writeRepoCredentials(ctx, q, codec, workspaceID, identities, token)
		if err != nil {
			report.Failed++
			slog.Error("agent_secrets migrate-repo-credentials: a repository credential could not be stored; the workspace credential is kept for the next run",
				append(logAttrs, "error", err)...)
			continue
		}

		if _, err := q.DeleteWorkspaceCredential(ctx, db.DeleteWorkspaceCredentialParams{
			WorkspaceID: workspaceID,
			Key:         issueworkflow.RetiredGitLabTokenKey,
		}); err != nil {
			report.Failed++
			slog.Error("agent_secrets migrate-repo-credentials: the repository credentials are stored but the workspace credential could not be deleted; the next run finishes the job",
				append(logAttrs, "error", err)...)
			continue
		}

		report.Migrated++
		report.Repositories += written
	}
	return report, nil
}

// writeRepoCredentials stores the token for every identity that has none yet and
// returns how many rows it wrote.
func writeRepoCredentials(ctx context.Context, q *db.Queries, codec *Codec, workspaceID pgtype.UUID, identities []string, token []byte) (int, error) {
	written := 0
	for _, identity := range identities {
		plain, sealed, err := codec.Write(FieldWorkspaceRepoCredentialValue, workspaceID, token, repoCredentialPlaceholder)
		if err != nil {
			return written, fmt.Errorf("seal credential for %s: %w", identity, err)
		}
		inserted, err := q.InsertWorkspaceRepoCredentialIfAbsent(ctx, db.InsertWorkspaceRepoCredentialIfAbsentParams{
			WorkspaceID:  workspaceID,
			RepoIdentity: identity,
			Value:        string(plain),
			Sealed:       sealed,
		})
		if err != nil {
			return written, fmt.Errorf("store credential for %s: %w", identity, err)
		}
		written += int(inserted)
	}
	return written, nil
}

// migratableIdentities returns the identities the retired workspace token
// authenticated, and how many of the workspace's repositories it never reached.
//
// The retired derivation scoped one Authorization header to the single origin
// every http(s) repository shared, and injected nothing when a workspace spread
// its repositories over several hosts. Copying the token onto every repository
// instead would hand it to a host it never authenticated — a GitLab token
// written onto a github.com repository is sent to GitHub on the next clone — so
// a workspace that spans origins migrates nothing.
func migratableIdentities(urls []string) ([]string, int) {
	origin := ""
	mixed := false
	for _, raw := range urls {
		current, ok := repoid.HTTPOrigin(raw)
		if !ok {
			continue
		}
		if origin == "" {
			origin = current
			continue
		}
		if current != origin {
			mixed = true
			break
		}
	}

	// `seen` counts every repository once, so a repository listed in two
	// spellings is one entry; `migrated` guards the same identity against being
	// written twice.
	seen := make(map[string]struct{}, len(urls))
	migrated := make(map[string]struct{}, len(urls))
	identities := make([]string, 0, len(urls))
	for _, raw := range urls {
		identity := repoid.Identity(raw)
		if identity == "" {
			continue
		}
		seen[identity] = struct{}{}
		if mixed {
			continue
		}
		if current, ok := repoid.HTTPOrigin(raw); !ok || current != origin {
			continue
		}
		if _, duplicate := migrated[identity]; duplicate {
			continue
		}
		migrated[identity] = struct{}{}
		identities = append(identities, identity)
	}
	return identities, len(seen) - len(identities)
}

// workspaceRepoURLs returns every clone URL the workspace can check out: the
// workspace repository list plus every github_repo resource its projects bind.
// A project-bound repository is absent from the workspace list, but the daemon
// clones it all the same.
func workspaceRepoURLs(ctx context.Context, q *db.Queries, workspaceID pgtype.UUID) ([]string, error) {
	ws, err := q.GetWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("get workspace: %w", err)
	}

	var urls []string
	if len(ws.Repos) > 0 {
		var repos []struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(ws.Repos, &repos); err != nil {
			return nil, fmt.Errorf("decode workspace repositories: %w", err)
		}
		for _, repo := range repos {
			urls = append(urls, repo.URL)
		}
	}

	refs, err := q.ListWorkspaceRepoResourceRefs(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace repo resources: %w", err)
	}
	for _, ref := range refs {
		var payload struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(ref, &payload) != nil {
			continue
		}
		urls = append(urls, payload.URL)
	}
	return urls, nil
}
