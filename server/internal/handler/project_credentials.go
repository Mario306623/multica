package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/agentenv"
	"github.com/multica-ai/multica/server/internal/logger"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

// Project credentials are environment variables a workspace admin stores for
// one project. A run on that project's issues receives them, so a project
// keeps its own build settings (a Jenkins URL / job / user / API token) instead
// of sharing one workspace-wide set — and a project that stores none runs
// without them, which is what lets a workflow step skip a build.
//
// Values are write-only here, with one exception: the list endpoint returns the
// plaintext of the keys in projectCredentialReadableKeys, the build target an
// admin has to be able to check. Every other key — the Jenkins API token
// included — is written, rotated or removed, never read back.

const (
	projectCredentialActivityUpdated = "project_credential_updated"
	projectCredentialActivityDeleted = "project_credential_deleted"
)

// projectCredentialReadableKeys are the keys whose stored value the list
// endpoint reports in the clear. The set is exact: a key that is not named here
// keeps its value sealed, however it is spelled.
var projectCredentialReadableKeys = map[string]struct{}{
	"JENKINS_URL":  {},
	"JENKINS_JOB":  {},
	"JENKINS_USER": {},
}

const (
	maxProjectCredentialKeyLength   = 128
	maxProjectCredentialValueLength = 8 << 10
	maxProjectCredentialsPerProject = 100
)

// ProjectCredentialSummary is one stored credential. Value is filled in only
// for the keys in projectCredentialReadableKeys; every other key reports
// whether a value exists and nothing more.
type ProjectCredentialSummary struct {
	Key       string `json:"key"`
	HasValue  bool   `json:"has_value"`
	Value     string `json:"value,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

// ProjectCredentialListResponse is the wire shape of the list endpoint.
type ProjectCredentialListResponse struct {
	Credentials []ProjectCredentialSummary `json:"credentials"`
}

// UpsertProjectCredentialRequest is the body of the write endpoint.
type UpsertProjectCredentialRequest struct {
	Value string `json:"value"`
}

// authorizeProjectCredential enforces the per-request contract shared by the
// three credential endpoints: a workspace owner/admin, acting as a human, on a
// project inside that workspace. The router already gates the group, and this
// repeats the check so the handler cannot be mounted somewhere looser by
// accident. It returns the project and the acting member for the audit row.
func (h *Handler) authorizeProjectCredential(w http.ResponseWriter, r *http.Request) (db.Project, db.Member, bool) {
	projectUUID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "project id")
	if !ok {
		return db.Project{}, db.Member{}, false
	}
	workspaceID := h.resolveWorkspaceID(r)
	wsUUID, ok := parseUUIDOrBadRequest(w, workspaceID, "workspace id")
	if !ok {
		return db.Project{}, db.Member{}, false
	}

	// An agent run must never read or rotate the credentials every other run
	// on this project starts with, not even when its backing member is an
	// owner.
	actorType, _ := h.resolveActor(r, requestUserID(r), workspaceID)
	if actsAsAgent(r, actorType) {
		writeError(w, http.StatusForbidden, "agents may not access project credential endpoints")
		return db.Project{}, db.Member{}, false
	}

	member, ok := h.requireWorkspaceRole(w, r, workspaceID, "not found", "owner", "admin")
	if !ok {
		return db.Project{}, db.Member{}, false
	}

	project, err := h.Queries.GetProjectInWorkspace(r.Context(), db.GetProjectInWorkspaceParams{
		ID:          projectUUID,
		WorkspaceID: wsUUID,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "project not found")
		return db.Project{}, db.Member{}, false
	}
	return project, member, true
}

// validateProjectCredentialKey rejects names the runtime could not carry. A
// blocked name is refused rather than stored: the daemon drops it when it
// layers env onto a child process, so an accepted credential would look saved
// and never arrive.
func validateProjectCredentialKey(key string) string {
	if key == "" {
		return "key is required"
	}
	if len(key) > maxProjectCredentialKeyLength {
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

// ListProjectCredentials returns the stored keys, whether each has a value and
// — for the keys in projectCredentialReadableKeys — that value.
func (h *Handler) ListProjectCredentials(w http.ResponseWriter, r *http.Request) {
	project, _, ok := h.authorizeProjectCredential(w, r)
	if !ok {
		return
	}

	rows, err := h.Queries.ListProjectCredentials(r.Context(), db.ListProjectCredentialsParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list project credentials")
		return
	}
	out := make([]ProjectCredentialSummary, 0, len(rows))
	for _, row := range rows {
		summary := ProjectCredentialSummary{
			Key:       row.Key,
			HasValue:  projectCredentialHasValue(row),
			UpdatedAt: timestampToString(row.UpdatedAt),
		}
		if _, readable := projectCredentialReadableKeys[row.Key]; readable && summary.HasValue {
			// A value this replica cannot open is left out rather than failing
			// the list: the row still reports that it is configured, and the
			// read failure is already logged.
			if value, valueErr := h.projectCredentialValue(row); valueErr == nil {
				summary.Value = value
			}
		}
		out = append(out, summary)
	}
	writeJSON(w, http.StatusOK, ProjectCredentialListResponse{Credentials: out})
}

// UpsertProjectCredential stores or rotates one credential. The write and its
// audit row commit together: an audit outage must not leave an unaudited
// secret on disk. The response reports that the key now has a value and never
// echoes it back.
func (h *Handler) UpsertProjectCredential(w http.ResponseWriter, r *http.Request) {
	project, member, ok := h.authorizeProjectCredential(w, r)
	if !ok {
		return
	}
	key := strings.TrimSpace(chi.URLParam(r, "key"))
	if msg := validateProjectCredentialKey(key); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	var req UpsertProjectCredentialRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Value == "" {
		writeError(w, http.StatusBadRequest, "value is required")
		return
	}
	if len(req.Value) > maxProjectCredentialValueLength {
		writeError(w, http.StatusBadRequest, "value is too long")
		return
	}

	existing, err := h.Queries.GetProjectCredential(r.Context(), db.GetProjectCredentialParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
		Key:         key,
	})
	var isNew bool
	switch {
	case err == nil:
		isNew = !projectCredentialHasValue(existing)
	case errors.Is(err, pgx.ErrNoRows):
		isNew = true
	default:
		writeError(w, http.StatusInternalServerError, "failed to read project credential")
		return
	}
	if isNew {
		count, countErr := h.Queries.CountProjectCredentials(r.Context(), db.CountProjectCredentialsParams{
			ProjectID:   project.ID,
			WorkspaceID: project.WorkspaceID,
		})
		if countErr != nil {
			writeError(w, http.StatusInternalServerError, "failed to count project credentials")
			return
		}
		if count >= maxProjectCredentialsPerProject {
			writeError(w, http.StatusBadRequest, "this project already stores the maximum number of credentials")
			return
		}
	}

	value, sealed, err := h.sealProjectCredentialValue(project.WorkspaceID, req.Value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt credential")
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		slog.Error("project credential upsert: begin tx failed",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	row, err := qtx.UpsertProjectCredential(r.Context(), db.UpsertProjectCredentialParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
		Key:         key,
		Value:       value,
		ValueSealed: sealed,
	})
	if err != nil {
		slog.Warn("upsert project credential failed",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}

	if err := h.auditProjectCredential(r, qtx, project, member, projectCredentialActivityUpdated, key); err != nil {
		slog.Error("project_credential_updated audit write failed; rolling back write",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the credential was not saved")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("project credential upsert: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "failed to save credential")
		return
	}

	writeJSON(w, http.StatusOK, ProjectCredentialSummary{
		Key:       row.Key,
		HasValue:  projectCredentialHasValue(row),
		UpdatedAt: timestampToString(row.UpdatedAt),
	})
}

// DeleteProjectCredential removes one credential.
func (h *Handler) DeleteProjectCredential(w http.ResponseWriter, r *http.Request) {
	project, member, ok := h.authorizeProjectCredential(w, r)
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

	deleted, err := qtx.DeleteProjectCredential(r.Context(), db.DeleteProjectCredentialParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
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

	if err := h.auditProjectCredential(r, qtx, project, member, projectCredentialActivityDeleted, key); err != nil {
		slog.Error("project_credential_deleted audit write failed; rolling back delete",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID), "key", key)...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the credential was not deleted")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete credential")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// auditProjectCredential records who touched which key. The details carry the
// project id and the key name, never the value.
func (h *Handler) auditProjectCredential(r *http.Request, q *db.Queries, project db.Project, member db.Member, action, key string) error {
	details, _ := json.Marshal(map[string]any{
		"workspace_id": uuidToString(project.WorkspaceID),
		"project_id":   uuidToString(project.ID),
		"key":          key,
	})
	_, err := q.CreateActivity(r.Context(), db.CreateActivityParams{
		ID:          dbid.NewV7(),
		WorkspaceID: project.WorkspaceID,
		IssueID:     pgtype.UUID{}, // credentials are not tied to an issue
		ActorType:   pgtype.Text{String: "member", Valid: true},
		ActorID:     parseUUID(uuidToString(member.UserID)),
		Action:      action,
		Details:     details,
	})
	return err
}
