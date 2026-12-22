-- ==============================
-- Workspace repository credential
-- ==============================
-- The git credential an admin stores for one repository, so a workspace whose
-- repositories sit in different GitLab groups authenticates each of them on
-- its own. repo_identity is the protocol-agnostic host+path identity of the
-- clone URL, so the ssh and https spellings of one repository share a row.
-- The value / value_sealed pair follows the agentsecret contract, so only
-- internal/handler/agent_secrets.go reads or writes these columns.

-- name: ListWorkspaceRepoCredentials :many
SELECT * FROM workspace_repo_credential
WHERE workspace_id = $1
ORDER BY repo_identity ASC;

-- name: GetWorkspaceRepoCredential :one
SELECT * FROM workspace_repo_credential
WHERE workspace_id = $1 AND repo_identity = $2;

-- name: CountWorkspaceRepoCredentials :one
SELECT COUNT(*)::bigint FROM workspace_repo_credential
WHERE workspace_id = $1;

-- name: UpsertWorkspaceRepoCredential :one
-- One row per (workspace, repo): saving an existing repository rotates its
-- value in place rather than creating a duplicate row.
INSERT INTO workspace_repo_credential (workspace_id, repo_identity, value, value_sealed)
VALUES ($1, $2, $3, $4)
ON CONFLICT (workspace_id, repo_identity) DO UPDATE SET
    value        = EXCLUDED.value,
    value_sealed = EXCLUDED.value_sealed,
    updated_at   = now()
RETURNING *;

-- name: DeleteWorkspaceRepoCredential :execrows
DELETE FROM workspace_repo_credential
WHERE workspace_id = $1 AND repo_identity = $2;
