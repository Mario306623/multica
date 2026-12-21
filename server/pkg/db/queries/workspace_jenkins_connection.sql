-- ================================
-- Workspace Jenkins connection
-- ================================
-- One Jenkins instance a workspace stores once: its URL, the user and the API
-- token builds authenticate with. A project binds to a connection and names
-- the job to build, so the credential lives here instead of in every project.
-- The token / token_sealed pair follows the agentsecret contract, so only
-- internal/handler/agent_secrets.go reads or writes these columns.

-- name: ListJenkinsConnections :many
SELECT * FROM workspace_jenkins_connection
WHERE workspace_id = $1
ORDER BY name ASC;

-- name: GetJenkinsConnection :one
SELECT * FROM workspace_jenkins_connection
WHERE id = $1 AND workspace_id = $2;

-- name: CountJenkinsConnections :one
SELECT COUNT(*)::bigint FROM workspace_jenkins_connection
WHERE workspace_id = $1;

-- name: CreateJenkinsConnection :one
INSERT INTO workspace_jenkins_connection (id, workspace_id, name, url, username, token, token_sealed)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateJenkinsConnection :one
-- The API token is rotated on its own, so an edit that leaves it blank keeps
-- the stored one and never reads it back.
UPDATE workspace_jenkins_connection
SET name       = $3,
    url        = $4,
    username   = $5,
    updated_at = now()
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: SetJenkinsConnectionToken :one
UPDATE workspace_jenkins_connection
SET token        = $3,
    token_sealed = $4,
    updated_at   = now()
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: DeleteJenkinsConnection :execrows
DELETE FROM workspace_jenkins_connection
WHERE id = $1 AND workspace_id = $2;
