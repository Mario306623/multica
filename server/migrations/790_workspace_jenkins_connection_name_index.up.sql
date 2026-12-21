-- Connection names are unique per workspace so the project page can name one
-- unambiguously. The handler also refuses a name that differs only by case.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS uq_workspace_jenkins_connection_name ON workspace_jenkins_connection (workspace_id, name);
