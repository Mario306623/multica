CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS project_jenkins_daily_sequence_pkey_idx ON project_jenkins_daily_sequence (project_id, build_date);
