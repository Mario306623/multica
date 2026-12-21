package handler

import (
	"encoding/json"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/agentsecret"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// This file is the only place in the handler package that reads or writes the
// raw secret-bearing columns: agent.custom_env / custom_args / mcp_config,
// workspace_mcp_server.config, workspace_credential.value,
// project_credential.value and workspace_jenkins_connection.token, plus their
// *_sealed siblings. Everything else goes through these helpers so a sealed
// value is never mistaken for the plaintext one
// (TestAgentSecretColumnsOnlyAccessedThroughCodec enforces it).

var (
	agentEnvPlaceholder  = []byte("{}")
	agentArgsPlaceholder = []byte("[]")
	// A sealed credential leaves an inert empty string behind, so a reader
	// that cannot open it sees "no credential" instead of ciphertext.
	workspaceCredentialPlaceholder = []byte("")
	// Same contract for a project credential; a separate name keeps the two
	// columns' helpers readable at their call sites.
	projectCredentialPlaceholder = []byte("")
	// Same contract for a Jenkins connection's API token.
	jenkinsConnectionTokenPlaceholder = []byte("")
)

func logAgentSecretReadFailure(field agentsecret.Field, rowID pgtype.UUID, err error) {
	// err is one of the agentsecret sentinels and never carries row bytes.
	slog.Error("agent secret: cannot open sealed value", "field", string(field), "row_id", uuidToString(rowID), "error", err)
}

// agentCustomEnv returns the agent's custom_env map, never nil. A malformed
// document decodes to an empty map (logged), matching the pre-encryption
// behaviour; a sealed value that cannot be opened is an error.
func (h *Handler) agentCustomEnv(a db.Agent) (map[string]string, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldAgentCustomEnv, a.WorkspaceID, a.CustomEnv, a.CustomEnvSealed)
	if err != nil {
		logAgentSecretReadFailure(agentsecret.FieldAgentCustomEnv, a.ID, err)
		return nil, err
	}
	out := map[string]string{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		slog.Warn("failed to unmarshal agent custom_env", "agent_id", uuidToString(a.ID), "error", err)
		return map[string]string{}, nil
	}
	if out == nil {
		return map[string]string{}, nil
	}
	return out, nil
}

// agentCustomArgs returns the agent's custom_args list, never nil.
func (h *Handler) agentCustomArgs(a db.Agent) ([]string, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldAgentCustomArgs, a.WorkspaceID, a.CustomArgs, a.CustomArgsSealed)
	if err != nil {
		logAgentSecretReadFailure(agentsecret.FieldAgentCustomArgs, a.ID, err)
		return nil, err
	}
	var out []string
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			slog.Warn("failed to unmarshal agent custom_args", "agent_id", uuidToString(a.ID), "error", err)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// agentMcpConfig returns the agent's mcp_config document, nil when unset.
func (h *Handler) agentMcpConfig(a db.Agent) (json.RawMessage, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldAgentMcpConfig, a.WorkspaceID, a.McpConfig, a.McpConfigSealed)
	if err != nil {
		logAgentSecretReadFailure(agentsecret.FieldAgentMcpConfig, a.ID, err)
		return nil, err
	}
	if raw == nil {
		return nil, nil
	}
	return json.RawMessage(raw), nil
}

// workspaceMcpServerConfig returns one workspace MCP server entry.
func (h *Handler) workspaceMcpServerConfig(workspaceID, serverID pgtype.UUID, plain, sealed []byte) (json.RawMessage, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldWorkspaceMcpServerConfig, workspaceID, plain, sealed)
	if err != nil {
		logAgentSecretReadFailure(agentsecret.FieldWorkspaceMcpServerConfig, serverID, err)
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// mcpServerTransport opens a stored entry just far enough to name its
// transport; an entry that cannot be opened reports "unknown".
func (h *Handler) mcpServerTransport(workspaceID, serverID pgtype.UUID, plain, sealed []byte) string {
	config, err := h.workspaceMcpServerConfig(workspaceID, serverID, plain, sealed)
	if err != nil {
		return "unknown"
	}
	return mcpTransportOf(config)
}

func (h *Handler) workspaceMcpServerTransport(server db.WorkspaceMcpServer) string {
	return h.mcpServerTransport(server.WorkspaceID, server.ID, server.Config, server.ConfigSealed)
}

func (h *Handler) agentMcpServerTransport(row db.ListAgentMcpServersRow) string {
	return h.mcpServerTransport(row.WorkspaceID, row.ID, row.Config, row.ConfigSealed)
}

// boundMcpServerConfig returns the entry of a workspace MCP server bound to
// agentID, as read for a claim.
func (h *Handler) boundMcpServerConfig(agentID pgtype.UUID, server db.ListEnabledAgentMcpServersRow) (json.RawMessage, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldWorkspaceMcpServerConfig, server.WorkspaceID, server.Config, server.ConfigSealed)
	if err != nil {
		slog.Error("agent secret: cannot open sealed value",
			"field", agentsecret.FieldWorkspaceMcpServerConfig, "agent_id", uuidToString(agentID), "server", server.Name, "error", err)
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// sealAgentCustomEnv returns the (custom_env, custom_env_sealed) pair to store.
func (h *Handler) sealAgentCustomEnv(workspaceID pgtype.UUID, raw []byte) ([]byte, []byte, error) {
	return h.AgentSecrets.Write(agentsecret.FieldAgentCustomEnv, workspaceID, raw, agentEnvPlaceholder)
}

// sealAgentCustomArgs returns the (custom_args, custom_args_sealed) pair.
func (h *Handler) sealAgentCustomArgs(workspaceID pgtype.UUID, raw []byte) ([]byte, []byte, error) {
	return h.AgentSecrets.Write(agentsecret.FieldAgentCustomArgs, workspaceID, raw, agentArgsPlaceholder)
}

// sealAgentMcpConfig returns the (mcp_config, mcp_config_sealed) pair. A nil
// document stores NULL in both.
func (h *Handler) sealAgentMcpConfig(workspaceID pgtype.UUID, raw []byte) ([]byte, []byte, error) {
	return h.AgentSecrets.Write(agentsecret.FieldAgentMcpConfig, workspaceID, raw, nil)
}

// sealWorkspaceMcpServerConfig returns the (config, config_sealed) pair.
func (h *Handler) sealWorkspaceMcpServerConfig(workspaceID pgtype.UUID, raw []byte) ([]byte, []byte, error) {
	return h.AgentSecrets.Write(agentsecret.FieldWorkspaceMcpServerConfig, workspaceID, raw, nil)
}

// workspaceCredentialHasValue reports whether a stored credential row carries
// a value, without opening it. The list endpoint answers "is something
// configured here" without touching the secret.
func workspaceCredentialHasValue(row db.WorkspaceCredential) bool {
	return len(row.ValueSealed) > 0 || row.Value != ""
}

// workspaceCredentialValue returns one stored credential's plaintext value.
func (h *Handler) workspaceCredentialValue(row db.WorkspaceCredential) (string, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldWorkspaceCredentialValue, row.WorkspaceID, []byte(row.Value), row.ValueSealed)
	if err != nil {
		// err is one of the agentsecret sentinels and never carries row bytes.
		slog.Error("agent secret: cannot open sealed value",
			"field", string(agentsecret.FieldWorkspaceCredentialValue),
			"workspace_id", uuidToString(row.WorkspaceID), "key", row.Key, "error", err)
		return "", err
	}
	return string(raw), nil
}

// sealWorkspaceCredentialValue returns the (value, value_sealed) pair to store.
func (h *Handler) sealWorkspaceCredentialValue(workspaceID pgtype.UUID, plaintext string) (string, []byte, error) {
	plain, sealed, err := h.AgentSecrets.Write(agentsecret.FieldWorkspaceCredentialValue, workspaceID, []byte(plaintext), workspaceCredentialPlaceholder)
	if err != nil {
		return "", nil, err
	}
	return string(plain), sealed, nil
}

// openWorkspaceCredentials turns the rows of ListWorkspaceCredentials into an
// environment map, never nil. A row that cannot be opened fails the whole
// read: an agent launched with half of its credentials runs in a state no
// admin configured, which is worse than not launching.
func (h *Handler) openWorkspaceCredentials(rows []db.WorkspaceCredential) (map[string]string, error) {
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		value, err := h.workspaceCredentialValue(row)
		if err != nil {
			return nil, err
		}
		out[row.Key] = value
	}
	return out, nil
}

// projectCredentialHasValue reports whether a stored project credential row
// carries a value, without opening it, so a reader can answer "is something
// configured here" without touching the secret.
func projectCredentialHasValue(row db.ProjectCredential) bool {
	return len(row.ValueSealed) > 0 || row.Value != ""
}

// projectCredentialValue returns one stored project credential's plaintext.
func (h *Handler) projectCredentialValue(row db.ProjectCredential) (string, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldProjectCredentialValue, row.WorkspaceID, []byte(row.Value), row.ValueSealed)
	if err != nil {
		// err is one of the agentsecret sentinels and never carries row bytes.
		slog.Error("agent secret: cannot open sealed value",
			"field", string(agentsecret.FieldProjectCredentialValue),
			"workspace_id", uuidToString(row.WorkspaceID),
			"project_id", uuidToString(row.ProjectID), "key", row.Key, "error", err)
		return "", err
	}
	return string(raw), nil
}

// sealProjectCredentialValue returns the (value, value_sealed) pair to store.
func (h *Handler) sealProjectCredentialValue(workspaceID pgtype.UUID, plaintext string) (string, []byte, error) {
	plain, sealed, err := h.AgentSecrets.Write(agentsecret.FieldProjectCredentialValue, workspaceID, []byte(plaintext), projectCredentialPlaceholder)
	if err != nil {
		return "", nil, err
	}
	return string(plain), sealed, nil
}

// openProjectCredentials turns the rows of ListProjectCredentials into an
// environment map, never nil. A row that cannot be opened fails the whole
// read: a project credential decides whether an agent run builds, so launching
// with half of them would run a build no admin configured.
func (h *Handler) openProjectCredentials(rows []db.ProjectCredential) (map[string]string, error) {
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		value, err := h.projectCredentialValue(row)
		if err != nil {
			return nil, err
		}
		out[row.Key] = value
	}
	return out, nil
}

// taskRuntimeMcpOverlay opens a task's per-run MCP overlay.
func (h *Handler) taskRuntimeMcpOverlay(task db.AgentTaskQueue, workspaceID pgtype.UUID) (json.RawMessage, error) {
	raw, err := h.AgentSecrets.OpenJSON(agentsecret.FieldTaskRuntimeMcpOverlay, workspaceID, task.RuntimeMcpOverlay)
	if err != nil {
		logAgentSecretReadFailure(agentsecret.FieldTaskRuntimeMcpOverlay, task.ID, err)
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// jenkinsConnectionHasToken reports whether a stored Jenkins connection carries
// an API token, without opening it, so a reader can answer "is this connection
// usable" without touching the secret.
func jenkinsConnectionHasToken(row db.WorkspaceJenkinsConnection) bool {
	return len(row.TokenSealed) > 0 || row.Token != ""
}

// jenkinsConnectionToken returns one connection's API token in plaintext.
func (h *Handler) jenkinsConnectionToken(row db.WorkspaceJenkinsConnection) (string, error) {
	raw, err := h.AgentSecrets.Read(agentsecret.FieldJenkinsConnectionToken, row.WorkspaceID, []byte(row.Token), row.TokenSealed)
	if err != nil {
		// err is one of the agentsecret sentinels and never carries row bytes.
		slog.Error("agent secret: cannot open sealed value",
			"field", string(agentsecret.FieldJenkinsConnectionToken),
			"workspace_id", uuidToString(row.WorkspaceID),
			"connection_id", uuidToString(row.ID), "error", err)
		return "", err
	}
	return string(raw), nil
}

// sealJenkinsConnectionToken returns the (token, token_sealed) pair to store.
func (h *Handler) sealJenkinsConnectionToken(workspaceID pgtype.UUID, plaintext string) (string, []byte, error) {
	plain, sealed, err := h.AgentSecrets.Write(agentsecret.FieldJenkinsConnectionToken, workspaceID, []byte(plaintext), jenkinsConnectionTokenPlaceholder)
	if err != nil {
		return "", nil, err
	}
	return string(plain), sealed, nil
}
