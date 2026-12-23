-- One personal space per (workspace, user). The partial unique index covers
-- only personal projects (personal_owner_id NOT NULL), leaving ordinary
-- projects unconstrained, and is the arbiter for the idempotent upsert.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS project_personal_space_uidx
    ON project (workspace_id, personal_owner_id)
    WHERE personal_owner_id IS NOT NULL;
