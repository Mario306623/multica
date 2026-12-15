-- =====================
-- Workspace credential
-- =====================
-- Environment variables a workspace admin stores once for the whole workspace:
-- an agent run receives them, and so does the git command the daemon uses to
-- clone and fetch a repository. The value / value_sealed pair follows the
-- agentsecret contract, so only internal/handler/agent_secrets.go reads or
-- writes these columns.

-- name: ListWorkspaceCredentials :many
SELECT * FROM workspace_credential
WHERE workspace_id = $1
ORDER BY key ASC;

-- name: GetWorkspaceCredential :one
SELECT * FROM workspace_credential
WHERE workspace_id = $1 AND key = $2;

-- name: CountWorkspaceCredentials :one
SELECT COUNT(*)::bigint FROM workspace_credential
WHERE workspace_id = $1;

-- name: UpsertWorkspaceCredential :one
-- One row per (workspace, key): saving an existing key rotates its value in
-- place rather than creating a duplicate row.
INSERT INTO workspace_credential (workspace_id, key, value, value_sealed)
VALUES ($1, $2, $3, $4)
ON CONFLICT (workspace_id, key) DO UPDATE SET
    value        = EXCLUDED.value,
    value_sealed = EXCLUDED.value_sealed,
    updated_at   = now()
RETURNING *;

-- name: DeleteWorkspaceCredential :execrows
DELETE FROM workspace_credential
WHERE workspace_id = $1 AND key = $2;
