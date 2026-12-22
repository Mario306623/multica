package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/repoid"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

// Repository credentials are the git tokens a workspace admin stores per
// repository, so a workspace whose repositories sit in different GitLab groups
// — or need different bot accounts — authenticates each of them on its own.
// A repository without a stored token is cloned and pushed without one, which
// is how a public or SSH-authenticated repository already behaves.
//
// The repository is named by URL in every request and stored as its identity
// (see repoid.Identity), so the ssh and https spellings of one repository share
// a row. Values never leave this file's read path in the clear: the list endpoint
// reports only whether a value exists, and the reveal endpoint hands out the
// plaintext after writing an audit row.

const (
	workspaceRepoCredentialActivityRevealed = "workspace_repo_credential_revealed"
	workspaceRepoCredentialActivityUpdated  = "workspace_repo_credential_updated"
	workspaceRepoCredentialActivityDeleted  = "workspace_repo_credential_deleted"
)

// maxWorkspaceRepoCredentialValueLength matches the workspace credential cap: a
// GitLab token is far shorter, and the limit exists so a request cannot push an
// unbounded secret into the table.
const maxWorkspaceRepoCredentialValueLength = 8 << 10

// WorkspaceRepoCredentialSummary is one stored repository credential without
// its value.
type WorkspaceRepoCredentialSummary struct {
	RepoIdentity string `json:"repo_identity"`
	HasValue     bool   `json:"has_value"`
	UpdatedAt    string `json:"updated_at"`
}

// WorkspaceRepoCredentialListResponse is the wire shape of the list endpoint.
type WorkspaceRepoCredentialListResponse struct {
	Credentials []WorkspaceRepoCredentialSummary `json:"credentials"`
}

// WorkspaceRepoCredentialValueResponse is the wire shape of the reveal endpoint.
type WorkspaceRepoCredentialValueResponse struct {
	RepoIdentity string `json:"repo_identity"`
	Value        string `json:"value"`
}

// UpsertWorkspaceRepoCredentialRequest is the body of the write endpoint.
type UpsertWorkspaceRepoCredentialRequest struct {
	RepoURL string `json:"repo_url"`
	Value   string `json:"value"`
}

// RevealWorkspaceRepoCredentialRequest is the body of the reveal endpoint.
type RevealWorkspaceRepoCredentialRequest struct {
	RepoURL string `json:"repo_url"`
}

// ListWorkspaceRepoCredentials returns the repositories that have a stored
// credential and whether each has a value. No value is read, so listing is not
// a reveal. Rows naming a repository the workspace no longer keeps are listed
// too, so an admin can see and delete them.
func (h *Handler) ListWorkspaceRepoCredentials(w http.ResponseWriter, r *http.Request) {
	idUUID, _, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}

	rows, err := h.Queries.ListWorkspaceRepoCredentials(r.Context(), idUUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list repository credentials")
		return
	}
	out := make([]WorkspaceRepoCredentialSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, WorkspaceRepoCredentialSummary{
			RepoIdentity: row.RepoIdentity,
			HasValue:     workspaceRepoCredentialHasValue(row),
			UpdatedAt:    timestampToString(row.UpdatedAt),
		})
	}
	writeJSON(w, http.StatusOK, WorkspaceRepoCredentialListResponse{Credentials: out})
}

// UpsertWorkspaceRepoCredential stores or rotates one repository's credential.
// The write and its audit row commit together: an audit outage must not leave
// an unaudited secret on disk.
func (h *Handler) UpsertWorkspaceRepoCredential(w http.ResponseWriter, r *http.Request) {
	idUUID, member, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}

	var req UpsertWorkspaceRepoCredentialRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	identity := repoid.Identity(req.RepoURL)
	if identity == "" {
		writeError(w, http.StatusBadRequest, "repo_url must name a repository")
		return
	}
	if req.Value == "" {
		writeError(w, http.StatusBadRequest, "value is required")
		return
	}
	if len(req.Value) > maxWorkspaceRepoCredentialValueLength {
		writeError(w, http.StatusBadRequest, "value is too long")
		return
	}

	value, sealed, err := h.sealWorkspaceRepoCredentialValue(idUUID, req.Value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt credential")
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		slog.Error("workspace repo credential upsert: begin tx failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "repo_identity", identity)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	row, err := qtx.UpsertWorkspaceRepoCredential(r.Context(), db.UpsertWorkspaceRepoCredentialParams{
		WorkspaceID:  idUUID,
		RepoIdentity: identity,
		Value:        value,
		ValueSealed:  sealed,
	})
	if err != nil {
		slog.Warn("upsert workspace repo credential failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "repo_identity", identity)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}

	if err := h.auditWorkspaceRepoCredential(r, qtx, idUUID, member, workspaceRepoCredentialActivityUpdated, identity); err != nil {
		slog.Error("workspace_repo_credential_updated audit write failed; rolling back write",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "repo_identity", identity)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the credential was not saved")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("workspace repo credential upsert: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "repo_identity", identity)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}

	writeJSON(w, http.StatusOK, WorkspaceRepoCredentialSummary{
		RepoIdentity: row.RepoIdentity,
		HasValue:     workspaceRepoCredentialHasValue(row),
		UpdatedAt:    timestampToString(row.UpdatedAt),
	})
}

// DeleteWorkspaceRepoCredential removes one repository's credential. The
// repository travels as a query parameter rather than a path segment: a clone
// URL carries slashes and a scheme, and a path-encoded repository is a
// needless source of routing mismatches.
func (h *Handler) DeleteWorkspaceRepoCredential(w http.ResponseWriter, r *http.Request) {
	idUUID, member, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}
	identity := repoid.Identity(r.URL.Query().Get("repo_url"))
	if identity == "" {
		writeError(w, http.StatusBadRequest, "repo_url must name a repository")
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete credential")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	deleted, err := qtx.DeleteWorkspaceRepoCredential(r.Context(), db.DeleteWorkspaceRepoCredentialParams{
		WorkspaceID:  idUUID,
		RepoIdentity: identity,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete credential")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "credential not found")
		return
	}

	if err := h.auditWorkspaceRepoCredential(r, qtx, idUUID, member, workspaceRepoCredentialActivityDeleted, identity); err != nil {
		slog.Error("workspace_repo_credential_deleted audit write failed; rolling back delete",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "repo_identity", identity)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the credential was not deleted")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete credential")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RevealWorkspaceRepoCredential returns one repository credential's plaintext
// value. Audit semantics are fail-closed, like the workspace credential
// reveal: a reveal we cannot record is indistinguishable from an unaudited
// one, so we refuse to serve the plaintext instead.
func (h *Handler) RevealWorkspaceRepoCredential(w http.ResponseWriter, r *http.Request) {
	idUUID, member, ok := h.authorizeWorkspaceCredential(w, r)
	if !ok {
		return
	}

	var req RevealWorkspaceRepoCredentialRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	identity := repoid.Identity(req.RepoURL)
	if identity == "" {
		writeError(w, http.StatusBadRequest, "repo_url must name a repository")
		return
	}

	row, err := h.Queries.GetWorkspaceRepoCredential(r.Context(), db.GetWorkspaceRepoCredentialParams{
		WorkspaceID:  idUUID,
		RepoIdentity: identity,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "credential not found")
		return
	}
	value, err := h.workspaceRepoCredentialValue(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read credential")
		return
	}

	if err := h.auditWorkspaceRepoCredential(r, h.Queries, idUUID, member, workspaceRepoCredentialActivityRevealed, identity); err != nil {
		slog.Error("workspace_repo_credential_revealed audit write failed; refusing to serve plaintext",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(idUUID), "repo_identity", identity)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; refusing to reveal a credential without a recorded reveal")
		return
	}

	writeJSON(w, http.StatusOK, WorkspaceRepoCredentialValueResponse{RepoIdentity: row.RepoIdentity, Value: value})
}

// auditWorkspaceRepoCredential records who touched which repository. The
// details carry the repository identity and never the value.
func (h *Handler) auditWorkspaceRepoCredential(r *http.Request, q *db.Queries, workspaceID pgtype.UUID, member db.Member, action, identity string) error {
	details, _ := json.Marshal(map[string]any{
		"workspace_id":  uuidToString(workspaceID),
		"repo_identity": identity,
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
