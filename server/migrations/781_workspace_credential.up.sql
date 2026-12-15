-- Workspace-scoped credentials: environment variables an admin stores once for
-- the whole workspace, so an agent run and the daemon's repository checkout
-- both receive them (GitLab / Jenkins / model API tokens and the like).
--
-- One row per (workspace, key). The primary key attaches after a concurrent
-- build (782, 783). No foreign keys (repo rule): a row outliving its workspace
-- is inert, because every read is scoped by workspace_id.
--
-- value / value_sealed follow the agentsecret column-pair contract: when
-- value_sealed is present it is authoritative and value holds an inert empty
-- string, so a reader that cannot open the sealed value sees "no credential"
-- rather than ciphertext.
CREATE TABLE IF NOT EXISTS workspace_credential (
    workspace_id UUID NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL DEFAULT '',
    value_sealed BYTEA,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON COLUMN workspace_credential.value IS
    'Plaintext credential while writes are unsealed; an inert empty string once value_sealed is authoritative.';

COMMENT ON COLUMN workspace_credential.value_sealed IS
    'AES-256-GCM sealed value (agentsecret v1, field workspace_credential.value). Authoritative when non-NULL.';
