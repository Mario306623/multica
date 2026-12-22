-- Per-repository git credentials: the token an admin stores for one repository,
-- so a workspace whose repositories sit in different GitLab groups — or need
-- different bot accounts — authenticates each of them on its own.
--
-- One row per (workspace, repo_identity). repo_identity is the protocol-
-- agnostic host+path identity of a clone URL, so the ssh and https spellings
-- of one repository share a credential and renaming a URL's spelling does not
-- silently orphan it. The primary key attaches after a concurrent build
-- (797, 798). No foreign keys (repo rule): a row outliving its workspace, or
-- naming a repository the workspace no longer keeps, is inert, because
-- derivation only reads identities a workspace repo or a project resource
-- actually names.
--
-- value / value_sealed follow the agentsecret column-pair contract: when
-- value_sealed is present it is authoritative and value holds an inert empty
-- string, so a reader that cannot open the sealed value sees "no credential"
-- rather than ciphertext.
CREATE TABLE IF NOT EXISTS workspace_repo_credential (
    workspace_id UUID NOT NULL,
    repo_identity TEXT NOT NULL,
    value TEXT NOT NULL DEFAULT '',
    value_sealed BYTEA,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON COLUMN workspace_repo_credential.repo_identity IS
    'Protocol-agnostic host+path identity of the repository clone URL, as repoid.Identity computes it.';

COMMENT ON COLUMN workspace_repo_credential.value IS
    'Plaintext credential while writes are unsealed; an inert empty string once value_sealed is authoritative.';

COMMENT ON COLUMN workspace_repo_credential.value_sealed IS
    'AES-256-GCM sealed value (agentsecret v1, field workspace_repo_credential.value). Authoritative when non-NULL.';
