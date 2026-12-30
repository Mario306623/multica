-- How many builds of one project's job the platform has already numbered today.
-- A build parameter value may carry the {{daily_seq}} placeholder, which a claim
-- resolves to the next number of the day (01-99, reset every day) so a job can
-- name its artifacts after the day's build count.
--
-- No foreign keys (repo rule): workspace teardown deletes these rows in the
-- same transaction, and a row whose project is gone is inert because every read
-- and write is scoped by project_id and workspace_id.
CREATE TABLE IF NOT EXISTS project_jenkins_daily_sequence (
    project_id UUID NOT NULL,
    workspace_id UUID NOT NULL,
    build_date DATE NOT NULL,
    last_seq INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
