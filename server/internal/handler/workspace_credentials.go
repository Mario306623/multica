package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/agentenv"
	"github.com/multica-ai/multica/server/internal/logger"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

// Workspace credentials are environment variables a workspace admin stores once
// for the whole workspace. An agent run receives them, and so does the git
// command the daemon uses to clone and fetch a repository — which is what lets
// an agent push a branch without a token baked into the daemon's own
// environment.
//
// Values never leave this file's read path in the clear: the list endpoint
// reports only whether a value exists, and the reveal endpoint hands out the
// plaintext after writing an audit row.

const (
	workspaceCredentialActivityRevealed = "workspace_credential_revealed"
	workspaceCredentialActivityUpdated  = "workspace_credential_updated"
	workspaceCredentialActivityDeleted  = "workspace_credential_deleted"
)

const (
	maxWorkspaceCredentialKeyLength     = 128
	maxWorkspaceCredentialValueLength   = 8 << 10
	maxWorkspaceCredentialsPerWorkspace = 100
)

// workspaceCredentialKeyPattern keeps a key a valid environment variable name,
// so it survives the trip through the daemon's child-process environment.
var workspaceCredentialKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// WorkspaceCredentialSummary is one stored credential without its value.
type WorkspaceCredentialSummary struct {
	Key       string `json:"key"`
	HasValue  bool   `json:"has_value"`
	UpdatedAt string `json:"updated_at"`
}

// WorkspaceCredentialListResponse is the wire shape of the list endpoint.
type WorkspaceCredentialListResponse struct {
	Credentials []WorkspaceCredentialSummary `json:"credentials"`
}

// WorkspaceCredentialValueResponse is the wire shape of the reveal endpoint.
type WorkspaceCredentialValueResponse struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// UpsertWorkspaceCredentialRequest is the body of the write endpoint.
type UpsertWorkspaceCredentialRequest struct {
	Value string `json:"value"`
}

// authorizeWorkspaceCredential enforces the per-request contract shared by the
// four credential endpoints: a workspace owner/admin, acting as a human. The
// router already gates the group, and this repeats the check so the handler
// cannot be mounted somewhere looser by accident. It returns the workspace id
// and the acting member for the audit row.
func (h *Handler) authorizeWorkspaceCredential(w http.ResponseWriter, r *http.Request) (pgtype.UUID, db.Member, bool) {
	workspaceID := workspaceIDFromURL(r, "id")
	idUUID, ok := parseUUIDOrBadRequest(w, workspaceID, "workspace id")
	if !ok {
		return pgtype.UUID{}, db.Member{}, false
	}

	// An agent run must never read or rotate the credentials every other agent
	// in the workspace runs with, not even when its backing member is an owner.
	actorType, _ := h.resolveActor(r, requestUserID(r), workspaceID)
	if actsAsAgent(r, actorType) {
		writeError(w, http.StatusForbidden, "agents may not access workspace credential endpoints")
		return pgtype.UUID{}, db.Member{}, false
	}

	member, ok := h.requireWorkspaceRole(w, r, workspaceID, "not found", "owner", "admin")
	if !ok {
		return pgtype.UUID{}, db.Member{}, false
	}
	return idUUID, member, true
}

// validateWorkspaceCredentialKey rejects names the runtime could not carry.
// A blocked name is refused rather than stored: the daemon drops it when it
// layers env onto a child process, so an accepted credential would look saved
// and never arrive.
func validateWorkspaceCredentialKey(key string) string {
	if key == "" {
		return "key is required"
	}
	if len(key) > maxWorkspaceCredentialKeyLength {
		return "key is too long"
	}
	if !workspaceCredentialKeyPattern.MatchString(key) {
		return "key must start with a letter or underscore and contain only letters, digits and underscores"
	}
	if agentenv.IsBlockedKey(key) {
		return "this name is reserved by the agent runtime and would be dropped before the agent starts"
	}
	return ""
}

// ListWorkspaceCredentials returns the stored keys and whether each has a
// value. No value is read, so listing is not a reveal.
func (h *Handler) ListWorkspaceCredentials(w http.ResponseWriter, r *http.Request) {
	idUUID, _, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}

	rows, err := h.Queries.ListWorkspaceCredentials(r.Context(), idUUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list workspace credentials")
		return
	}
	out := make([]WorkspaceCredentialSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, WorkspaceCredentialSummary{
			Key:       row.Key,
			HasValue:  workspaceCredentialHasValue(row),
			UpdatedAt: timestampToString(row.UpdatedAt),
		})
	}
	writeJSON(w, http.StatusOK, WorkspaceCredentialListResponse{Credentials: out})
}

// UpsertWorkspaceCredential stores or rotates one credential. The write and
// its audit row commit together: an audit outage must not leave an unaudited
// secret on disk.
func (h *Handler) UpsertWorkspaceCredential(w http.ResponseWriter, r *http.Request) {
	idUUID, member, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}
	key := strings.TrimSpace(chi.URLParam(r, "key"))
	if msg := validateWorkspaceCredentialKey(key); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	var req UpsertWorkspaceCredentialRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Value == "" {
		writeError(w, http.StatusBadRequest, "value is required")
		return
	}
	if len(req.Value) > maxWorkspaceCredentialValueLength {
		writeError(w, http.StatusBadRequest, "value is too long")
		return
	}

	existing, err := h.Queries.GetWorkspaceCredential(r.Context(), db.GetWorkspaceCredentialParams{
		WorkspaceID: idUUID,
		Key:         key,
	})
	isNew := err != nil
	if err == nil {
		if !workspaceCredentialHasValue(existing) {
			isNew = true
		}
	}
	if isNew {
		count, countErr := h.Queries.CountWorkspaceCredentials(r.Context(), idUUID)
		if countErr != nil {
			writeError(w, http.StatusInternalServerError, "failed to count workspace credentials")
			return
		}
		if count >= maxWorkspaceCredentialsPerWorkspace {
			writeError(w, http.StatusBadRequest, "this workspace already stores the maximum number of credentials")
			return
		}
	}

	value, sealed, err := h.sealWorkspaceCredentialValue(idUUID, req.Value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt credential")
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		slog.Error("workspace credential upsert: begin tx failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	row, err := qtx.UpsertWorkspaceCredential(r.Context(), db.UpsertWorkspaceCredentialParams{
		WorkspaceID: idUUID,
		Key:         key,
		Value:       value,
		ValueSealed: sealed,
	})
	if err != nil {
		slog.Warn("upsert workspace credential failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}

	if err := h.auditWorkspaceCredential(r, qtx, idUUID, member, workspaceCredentialActivityUpdated, key); err != nil {
		slog.Error("workspace_credential_updated audit write failed; rolling back write",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the credential was not saved")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("workspace credential upsert: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}

	writeJSON(w, http.StatusOK, WorkspaceCredentialSummary{
		Key:       row.Key,
		HasValue:  workspaceCredentialHasValue(row),
		UpdatedAt: timestampToString(row.UpdatedAt),
	})
}

// DeleteWorkspaceCredential removes one credential.
func (h *Handler) DeleteWorkspaceCredential(w http.ResponseWriter, r *http.Request) {
	idUUID, member, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}
	key := strings.TrimSpace(chi.URLParam(r, "key"))

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete credential")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	deleted, err := qtx.DeleteWorkspaceCredential(r.Context(), db.DeleteWorkspaceCredentialParams{
		WorkspaceID: idUUID,
		Key:         key,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete credential")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "credential not found")
		return
	}

	if err := h.auditWorkspaceCredential(r, qtx, idUUID, member, workspaceCredentialActivityDeleted, key); err != nil {
		slog.Error("workspace_credential_deleted audit write failed; rolling back delete",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the credential was not deleted")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete credential")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RevealWorkspaceCredential returns one credential's plaintext value. Audit
// semantics are fail-closed, like the agent env reveal: a reveal we cannot
// record is indistinguishable from an unaudited one, so we refuse to serve the
// plaintext instead.
func (h *Handler) RevealWorkspaceCredential(w http.ResponseWriter, r *http.Request) {
	idUUID, member, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}
	key := strings.TrimSpace(chi.URLParam(r, "key"))

	row, err := h.Queries.GetWorkspaceCredential(r.Context(), db.GetWorkspaceCredentialParams{
		WorkspaceID: idUUID,
		Key:         key,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "credential not found")
		return
	}
	value, err := h.workspaceCredentialValue(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read credential")
		return
	}

	if err := h.auditWorkspaceCredential(r, h.Queries, idUUID, member, workspaceCredentialActivityRevealed, key); err != nil {
		slog.Error("workspace_credential_revealed audit write failed; refusing to serve plaintext",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; refusing to reveal a credential without a recorded reveal")
		return
	}

	writeJSON(w, http.StatusOK, WorkspaceCredentialValueResponse{Key: row.Key, Value: value})
}

// mergeWorkspaceCredentialEnv layers the workspace credentials under the
// agent's own custom_env: an agent that sets the same name keeps its value, so
// a per-agent override stays possible.
func mergeWorkspaceCredentialEnv(workspaceEnv, agentEnv map[string]string) map[string]string {
	out := make(map[string]string, len(workspaceEnv)+len(agentEnv))
	for k, v := range workspaceEnv {
		out[k] = v
	}
	for k, v := range agentEnv {
		out[k] = v
	}
	return out
}

// auditWorkspaceCredential records who touched which key. The details carry
// the key name and never the value.
func (h *Handler) auditWorkspaceCredential(r *http.Request, q *db.Queries, workspaceID pgtype.UUID, member db.Member, action, key string) error {
	details, _ := json.Marshal(map[string]any{
		"workspace_id": uuidToString(workspaceID),
		"key":          key,
	})
	_, err := q.CreateActivity(r.Context(), db.CreateActivityParams{
		ID:          dbid.NewV7(),
		WorkspaceID: workspaceID,
		IssueID:     pgtype.UUID{}, // credentials are not tied to an issue
		ActorType:   pgtype.Text{String: "member", Valid: true},
		ActorID:     parseUUID(uuidToString(member.UserID)),
		Action:      action,
		Details:     details,
	})
	return err
}
