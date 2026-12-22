CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS workspace_repo_credential_pkey_idx ON workspace_repo_credential (workspace_id, repo_identity);
