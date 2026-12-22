-- Queries for `agent_secrets migrate-repo-credentials`, which moves a workspace's
-- stored GITLAB_TOKEN onto every repository the workspace can check out.
--
-- The read returns the raw column pair so the command can open the value under
-- the field it was sealed with and seal it again under the per-repository field:
-- the field name is bound into the ciphertext, so a sealed value cannot simply be
-- copied from one column to the other.
--
-- The insert never replaces a row. An admin who already stored a token for a
-- repository keeps it, and rerunning the command changes nothing.

-- name: ListWorkspaceCredentialSecretsForKey :many
SELECT workspace_id, value, value_sealed
FROM workspace_credential
WHERE key = @key::text
ORDER BY workspace_id;

-- name: InsertWorkspaceRepoCredentialIfAbsent :execrows
INSERT INTO workspace_repo_credential (workspace_id, repo_identity, value, value_sealed)
VALUES (@workspace_id, @repo_identity, @value::text, @sealed::bytea)
ON CONFLICT (workspace_id, repo_identity) DO NOTHING;
