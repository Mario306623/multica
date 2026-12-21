-- The Jenkins job one project builds, and the workspace connection it builds
-- through. One row per project: a project builds one job.
--
-- No foreign keys (repo rule): deleting a connection removes its bindings in
-- the same transaction, and a binding whose project is gone is inert because
-- every read is scoped by project_id and workspace_id.
CREATE TABLE IF NOT EXISTS project_jenkins_binding (
    project_id UUID NOT NULL,
    workspace_id UUID NOT NULL,
    connection_id UUID NOT NULL,
    job TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
