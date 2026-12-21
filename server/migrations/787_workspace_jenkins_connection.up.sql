-- Workspace-level Jenkins connections: the URL, user and API token of one
-- Jenkins instance, stored once for the workspace instead of once per project.
-- A project binds to a connection and names the job to build, so a workspace
-- that builds many projects on one Jenkins keeps one credential.
--
-- One row per connection. No foreign keys (repo rule): a row outliving its
-- workspace is inert, because every read is scoped by workspace_id.
--
-- token / token_sealed follow the agentsecret column-pair contract: when
-- token_sealed is present it is authoritative and token holds an inert empty
-- string, so a reader that cannot open the sealed value sees "no token" rather
-- than ciphertext.
CREATE TABLE IF NOT EXISTS workspace_jenkins_connection (
    id UUID NOT NULL,
    workspace_id UUID NOT NULL,
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    username TEXT NOT NULL DEFAULT '',
    token TEXT NOT NULL DEFAULT '',
    token_sealed BYTEA,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON COLUMN workspace_jenkins_connection.token IS
    'Plaintext API token while writes are unsealed; an inert empty string once token_sealed is authoritative.';

COMMENT ON COLUMN workspace_jenkins_connection.token_sealed IS
    'AES-256-GCM sealed token (agentsecret v1, field workspace_jenkins_connection.token). Authoritative when non-NULL.';
