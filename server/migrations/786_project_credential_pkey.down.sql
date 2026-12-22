-- 795 drops project_credential, so this rollback can run against a database
-- where the table is already gone.
ALTER TABLE IF EXISTS project_credential DROP CONSTRAINT IF EXISTS project_credential_pkey;
