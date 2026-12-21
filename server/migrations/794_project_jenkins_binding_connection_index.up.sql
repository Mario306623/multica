-- Deleting a connection clears the projects bound to it, and the settings page
-- reports how many a connection serves.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_project_jenkins_binding_connection ON project_jenkins_binding (workspace_id, connection_id);
