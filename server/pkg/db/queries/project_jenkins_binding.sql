-- =========================
-- Project Jenkins binding
-- =========================
-- The Jenkins job one project builds, and the workspace connection it builds
-- through. One row per project: a project builds one job.

-- name: GetProjectJenkinsBinding :one
SELECT * FROM project_jenkins_binding
WHERE project_id = $1 AND workspace_id = $2;

-- name: UpsertProjectJenkinsBinding :one
-- One row per project: binding again replaces the connection and the job.
INSERT INTO project_jenkins_binding (project_id, workspace_id, connection_id, job)
VALUES ($1, $2, $3, $4)
ON CONFLICT (project_id) DO UPDATE SET
    connection_id = EXCLUDED.connection_id,
    job           = EXCLUDED.job,
    updated_at    = now()
RETURNING *;

-- name: DeleteProjectJenkinsBinding :execrows
DELETE FROM project_jenkins_binding
WHERE project_id = $1 AND workspace_id = $2;

-- name: DeleteProjectJenkinsBindingsByConnection :execrows
DELETE FROM project_jenkins_binding
WHERE workspace_id = $1 AND connection_id = $2;

-- name: CountProjectJenkinsBindingsByConnection :one
SELECT COUNT(*)::bigint FROM project_jenkins_binding
WHERE workspace_id = $1 AND connection_id = $2;
