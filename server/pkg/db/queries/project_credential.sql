-- =====================
-- Project credential
-- =====================
-- Environment variables a workspace admin stores for one project: an agent run
-- on that project's issues receives them, so a project keeps its own build
-- settings (a Jenkins URL / job / user / API token) instead of sharing one
-- workspace-wide set. The value / value_sealed pair follows the agentsecret
-- contract, so only internal/handler/agent_secrets.go reads or writes these
-- columns.

-- name: ListProjectCredentials :many
SELECT * FROM project_credential
WHERE project_id = $1 AND workspace_id = $2
ORDER BY key ASC;

-- name: GetProjectCredential :one
SELECT * FROM project_credential
WHERE project_id = $1 AND workspace_id = $2 AND key = $3;

-- name: CountProjectCredentials :one
SELECT COUNT(*)::bigint FROM project_credential
WHERE project_id = $1 AND workspace_id = $2;

-- name: UpsertProjectCredential :one
-- One row per (project, key): saving an existing key rotates its value in place
-- rather than creating a duplicate row.
INSERT INTO project_credential (project_id, workspace_id, key, value, value_sealed)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (project_id, key) DO UPDATE SET
    value        = EXCLUDED.value,
    value_sealed = EXCLUDED.value_sealed,
    updated_at   = now()
RETURNING *;

-- name: DeleteProjectCredential :execrows
DELETE FROM project_credential
WHERE project_id = $1 AND workspace_id = $2 AND key = $3;
