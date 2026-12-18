-- Project-scoped credentials: environment variables a workspace admin stores for
-- one project, so an agent run on that project's issues receives them (a
-- project's Jenkins URL / job / user / API token and the like) instead of every
-- agent in the workspace sharing one set.
--
-- One row per (project, key). The primary key attaches after a concurrent build
-- (785, 786). No foreign keys (repo rule): a row outliving its project is inert,
-- because every read is scoped by project_id and workspace_id.
--
-- value / value_sealed follow the agentsecret column-pair contract: when
-- value_sealed is present it is authoritative and value holds an inert empty
-- string, so a reader that cannot open the sealed value sees "no credential"
-- rather than ciphertext.
CREATE TABLE IF NOT EXISTS project_credential (
    project_id UUID NOT NULL,
    workspace_id UUID NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL DEFAULT '',
    value_sealed BYTEA,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON COLUMN project_credential.value IS
    'Plaintext credential while writes are unsealed; an inert empty string once value_sealed is authoritative.';

COMMENT ON COLUMN project_credential.value_sealed IS
    'AES-256-GCM sealed value (agentsecret v1, field project_credential.value). Authoritative when non-NULL.';
