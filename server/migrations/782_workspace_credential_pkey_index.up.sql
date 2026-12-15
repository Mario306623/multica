CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS workspace_credential_pkey_idx ON workspace_credential (workspace_id, key);
