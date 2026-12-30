package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/logger"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

// A project Jenkins binding names the job one project builds, the workspace
// connection it builds through, and the parameters the build is triggered with.
// The credential lives in the connection (workspace_jenkins.go), so a project
// only stores a choice: which connection, which job, and which parameters.
//
// A binding is the project's build target, so only a workspace owner/admin,
// acting as a human, on a project inside that workspace may read or change it,
// and a run on the project receives the connection's JENKINS_URL /
// JENKINS_USER / JENKINS_API_TOKEN with the bound job and, when the job takes
// parameters, the JENKINS_BUILD_PARAMS query string to trigger it with.

const (
	projectJenkinsActivityUpdated = "project_jenkins_binding_updated"
	projectJenkinsActivityDeleted = "project_jenkins_binding_deleted"
)

const (
	maxProjectJenkinsJobLength        = 256
	maxProjectJenkinsBuildParams      = 32
	maxProjectJenkinsParamNameLength  = 64
	maxProjectJenkinsParamValueLength = 1024
	// maxProjectJenkinsDailySequence is the last number a day hands out: a
	// value that names an artifact (a version directory) must stay inside the
	// two digits the job formats it into.
	maxProjectJenkinsDailySequence = 99
	// projectJenkinsDailySequencePlaceholder is the only placeholder a
	// parameter value may carry. A claim replaces it with the day's next build
	// number, zero-padded to two digits.
	projectJenkinsDailySequencePlaceholder = "{{daily_seq}}"
)

// projectJenkinsParamNamePattern is the shape of a name Jenkins can address a
// build parameter by.
var projectJenkinsParamNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// ProjectJenkinsBuildParam is one parameter a build of the bound job is
// triggered with. Value is stored as written; only a claim resolves the
// placeholder in it.
type ProjectJenkinsBuildParam struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ProjectJenkinsBinding is one project's build target.
type ProjectJenkinsBinding struct {
	ConnectionID   string                     `json:"connection_id"`
	ConnectionName string                     `json:"connection_name"`
	Job            string                     `json:"job"`
	BuildParams    []ProjectJenkinsBuildParam `json:"build_params"`
	UpdatedAt      string                     `json:"updated_at"`
}

// ProjectJenkinsBindingResponse is the wire shape of the read endpoint.
// Binding is null when the project builds no job.
type ProjectJenkinsBindingResponse struct {
	Binding *ProjectJenkinsBinding `json:"binding"`
}

// UpsertProjectJenkinsBindingRequest is the body of the write endpoint.
type UpsertProjectJenkinsBindingRequest struct {
	ConnectionID string                     `json:"connection_id"`
	Job          string                     `json:"job"`
	BuildParams  []ProjectJenkinsBuildParam `json:"build_params"`
}

// validateProjectJenkinsJob rejects a job name a Jenkins instance could not
// address. The value is a full name ("folder/job"), so it may carry slashes
// but never a control character or a leading/trailing separator.
func validateProjectJenkinsJob(job string) string {
	if job == "" {
		return "job is required"
	}
	if len(job) > maxProjectJenkinsJobLength {
		return "job is too long"
	}
	if strings.ContainsAny(job, "\r\n\t") {
		return "job must not contain control characters"
	}
	if strings.HasPrefix(job, "/") || strings.HasSuffix(job, "/") {
		return "job must be a full job name without leading or trailing slashes"
	}
	return ""
}

// normalizeProjectJenkinsBuildParams trims the parameter names and rejects a
// list a job could not be triggered with: a name Jenkins cannot address, a
// value carrying a control character, or two rows naming the same parameter.
func normalizeProjectJenkinsBuildParams(params []ProjectJenkinsBuildParam) ([]ProjectJenkinsBuildParam, string) {
	if len(params) > maxProjectJenkinsBuildParams {
		return nil, "too many build parameters"
	}
	normalized := make([]ProjectJenkinsBuildParam, 0, len(params))
	seen := make(map[string]struct{}, len(params))
	for _, param := range params {
		name := strings.TrimSpace(param.Name)
		if name == "" {
			return nil, "build parameter name is required"
		}
		if len(name) > maxProjectJenkinsParamNameLength {
			return nil, "build parameter name is too long"
		}
		if !projectJenkinsParamNamePattern.MatchString(name) {
			return nil, "build parameter name must start with a letter or underscore and hold only letters, digits, underscore, dot or dash"
		}
		if _, duplicate := seen[name]; duplicate {
			return nil, "build parameter names must be unique"
		}
		seen[name] = struct{}{}
		if len(param.Value) > maxProjectJenkinsParamValueLength {
			return nil, "build parameter value is too long"
		}
		if strings.IndexFunc(param.Value, unicode.IsControl) >= 0 {
			return nil, "build parameter value must not contain control characters"
		}
		normalized = append(normalized, ProjectJenkinsBuildParam{Name: name, Value: param.Value})
	}
	return normalized, ""
}

// decodeProjectJenkinsBuildParams reads the stored parameter list. An empty or
// absent column reads as no parameters.
func decodeProjectJenkinsBuildParams(raw []byte) ([]ProjectJenkinsBuildParam, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var params []ProjectJenkinsBuildParam
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	return params, nil
}

// authorizeProjectJenkinsBinding enforces the per-request contract shared by
// the three binding endpoints: a workspace owner/admin, acting as a human, on a
// project inside that workspace. The router already gates the group, and this
// repeats the check so the handler cannot be mounted somewhere looser by
// accident. It returns the project and the acting member for the audit row.
func (h *Handler) authorizeProjectJenkinsBinding(w http.ResponseWriter, r *http.Request) (db.Project, db.Member, bool) {
	projectUUID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "project id")
	if !ok {
		return db.Project{}, db.Member{}, false
	}
	workspaceID := h.resolveWorkspaceID(r)
	wsUUID, ok := parseUUIDOrBadRequest(w, workspaceID, "workspace id")
	if !ok {
		return db.Project{}, db.Member{}, false
	}

	// An agent run must never read or change the build target every other run
	// on this project starts with, not even when its backing member is an
	// owner.
	actorType, _ := h.resolveActor(r, requestUserID(r), workspaceID)
	if actsAsAgent(r, actorType) {
		writeError(w, http.StatusForbidden, "agents may not access the project Jenkins binding")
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

// GetProjectJenkinsBinding returns the project's build target, or null when it
// has none.
func (h *Handler) GetProjectJenkinsBinding(w http.ResponseWriter, r *http.Request) {
	project, _, ok := h.authorizeProjectJenkinsBinding(w, r)
	if !ok {
		return
	}

	binding, err := h.Queries.GetProjectJenkinsBinding(r.Context(), db.GetProjectJenkinsBindingParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeJSON(w, http.StatusOK, ProjectJenkinsBindingResponse{})
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "failed to read the Jenkins binding")
		return
	}

	connection, err := h.Queries.GetJenkinsConnection(r.Context(), db.GetJenkinsConnectionParams{
		ID:          binding.ConnectionID,
		WorkspaceID: project.WorkspaceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Deleting a connection clears its bindings, so this is a row left
		// behind by hand. It names nothing a run could build through, so the
		// project reads as unbound rather than as bound to a missing instance.
		writeJSON(w, http.StatusOK, ProjectJenkinsBindingResponse{})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the Jenkins connection")
		return
	}

	writeJSON(w, http.StatusOK, ProjectJenkinsBindingResponse{
		Binding: projectJenkinsBinding(binding, connection.Name),
	})
}

// PutProjectJenkinsBinding points the project at one job of one workspace
// connection. The write and its audit row commit together.
func (h *Handler) PutProjectJenkinsBinding(w http.ResponseWriter, r *http.Request) {
	project, member, ok := h.authorizeProjectJenkinsBinding(w, r)
	if !ok {
		return
	}

	var req UpsertProjectJenkinsBindingRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	if dec.Decode(&req) != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	connectionUUID, ok := parseUUIDOrBadRequest(w, strings.TrimSpace(req.ConnectionID), "connection id")
	if !ok {
		return
	}
	job := strings.TrimSpace(req.Job)
	if msg := validateProjectJenkinsJob(job); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	buildParams, msg := normalizeProjectJenkinsBuildParams(req.BuildParams)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	storedParams, err := json.Marshal(buildParams)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins binding")
		return
	}

	// The connection must belong to this project's workspace: a binding that
	// named another tenant's instance would have the claim read that tenant's
	// token.
	connection, err := h.Queries.GetJenkinsConnection(r.Context(), db.GetJenkinsConnectionParams{
		ID:          connectionUUID,
		WorkspaceID: project.WorkspaceID,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "Jenkins connection not found")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "failed to read the Jenkins connection")
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		slog.Error("project jenkins binding: begin tx failed",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins binding")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	binding, err := qtx.UpsertProjectJenkinsBinding(r.Context(), db.UpsertProjectJenkinsBindingParams{
		ProjectID:    project.ID,
		WorkspaceID:  project.WorkspaceID,
		ConnectionID: connection.ID,
		Job:          job,
		BuildParams:  storedParams,
	})
	if err != nil {
		slog.Warn("upsert project jenkins binding failed",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins binding")
		return
	}

	if err := h.auditProjectJenkinsBinding(r, qtx, project, member, projectJenkinsActivityUpdated, binding); err != nil {
		slog.Error("project_jenkins_binding_updated audit write failed; rolling back write",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID))...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the binding was not saved")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("project jenkins binding: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins binding")
		return
	}

	writeJSON(w, http.StatusOK, ProjectJenkinsBindingResponse{
		Binding: projectJenkinsBinding(binding, connection.Name),
	})
}

// DeleteProjectJenkinsBinding unbinds the project, so its runs start without
// the connection's Jenkins settings.
func (h *Handler) DeleteProjectJenkinsBinding(w http.ResponseWriter, r *http.Request) {
	project, member, ok := h.authorizeProjectJenkinsBinding(w, r)
	if !ok {
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete the Jenkins binding")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	binding, err := qtx.GetProjectJenkinsBinding(r.Context(), db.GetProjectJenkinsBindingParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Jenkins binding not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the Jenkins binding")
		return
	}

	if _, err := qtx.DeleteProjectJenkinsBinding(r.Context(), db.DeleteProjectJenkinsBindingParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete the Jenkins binding")
		return
	}

	if err := h.auditProjectJenkinsBinding(r, qtx, project, member, projectJenkinsActivityDeleted, binding); err != nil {
		slog.Error("project_jenkins_binding_deleted audit write failed; rolling back delete",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID))...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the binding was not deleted")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("project jenkins binding delete: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "project_id", uuidToString(project.ID))...)
		writeError(w, http.StatusInternalServerError, "failed to delete the Jenkins binding")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// jenkinsBindingEnv turns a binding into the JENKINS_* environment a run on
// the project starts with. A connection that is gone or a token that cannot be
// opened is an error, not an empty build target: the project asked for a job to
// be built, so a claim must fail and be redelivered rather than run a step that
// silently skips the build.
func (h *Handler) jenkinsBindingEnv(ctx context.Context, binding db.ProjectJenkinsBinding) (map[string]string, error) {
	connection, err := h.Queries.GetJenkinsConnection(ctx, db.GetJenkinsConnectionParams{
		ID:          binding.ConnectionID,
		WorkspaceID: binding.WorkspaceID,
	})
	if err != nil {
		return nil, fmt.Errorf("get jenkins connection: %w", err)
	}
	token, err := h.jenkinsConnectionToken(connection)
	if err != nil {
		return nil, fmt.Errorf("open jenkins connection token: %w", err)
	}
	params, err := decodeProjectJenkinsBuildParams(binding.BuildParams)
	if err != nil {
		return nil, fmt.Errorf("read project jenkins build params: %w", err)
	}
	query, err := h.projectJenkinsBuildParamsQuery(ctx, binding, params)
	if err != nil {
		return nil, err
	}
	env := map[string]string{
		"JENKINS_URL":       connection.Url,
		"JENKINS_JOB":       binding.Job,
		"JENKINS_USER":      connection.Username,
		"JENKINS_API_TOKEN": token,
	}
	// A job that takes no parameters is triggered through /build, so the run
	// gets no query string to append rather than an empty one.
	if query != "" {
		env["JENKINS_BUILD_PARAMS"] = query
	}
	return env, nil
}

// projectJenkinsBuildParamsQuery renders the stored parameters as the query
// string a run appends to /buildWithParameters.
//
// A value carrying {{daily_seq}} resolves to the next build number of the day,
// and resolving it consumes that number: a redelivered claim therefore gets a
// fresh one instead of reusing a number an earlier build already named an
// artifact after. Only a parameter list that needs it pays for the allocation.
func (h *Handler) projectJenkinsBuildParamsQuery(ctx context.Context, binding db.ProjectJenkinsBinding, params []ProjectJenkinsBuildParam) (string, error) {
	if len(params) == 0 {
		return "", nil
	}
	sequence := ""
	if projectJenkinsBuildParamsNeedSequence(params) {
		next, err := h.Queries.NextProjectJenkinsDailySequence(ctx, db.NextProjectJenkinsDailySequenceParams{
			ProjectID:   binding.ProjectID,
			WorkspaceID: binding.WorkspaceID,
		})
		if err != nil {
			return "", fmt.Errorf("allocate project jenkins daily sequence: %w", err)
		}
		if next > maxProjectJenkinsDailySequence {
			return "", fmt.Errorf("project jenkins daily build sequence is exhausted: %d builds were already numbered today", maxProjectJenkinsDailySequence)
		}
		sequence = fmt.Sprintf("%02d", next)
	}

	var query strings.Builder
	for i, param := range params {
		if i > 0 {
			query.WriteByte('&')
		}
		query.WriteString(url.QueryEscape(param.Name))
		query.WriteByte('=')
		query.WriteString(url.QueryEscape(strings.ReplaceAll(param.Value, projectJenkinsDailySequencePlaceholder, sequence)))
	}
	return query.String(), nil
}

func projectJenkinsBuildParamsNeedSequence(params []ProjectJenkinsBuildParam) bool {
	for _, param := range params {
		if strings.Contains(param.Value, projectJenkinsDailySequencePlaceholder) {
			return true
		}
	}
	return false
}

func projectJenkinsBinding(row db.ProjectJenkinsBinding, connectionName string) *ProjectJenkinsBinding {
	params, err := decodeProjectJenkinsBuildParams(row.BuildParams)
	if err != nil {
		// A row whose stored parameters cannot be read still names a build
		// target; hiding the whole target would be worse than showing one
		// without its parameters.
		slog.Warn("project jenkins binding: stored build params are not valid JSON",
			"project_id", uuidToString(row.ProjectID), "error", err)
		params = nil
	}
	if params == nil {
		params = []ProjectJenkinsBuildParam{}
	}
	return &ProjectJenkinsBinding{
		ConnectionID:   uuidToString(row.ConnectionID),
		ConnectionName: connectionName,
		Job:            row.Job,
		BuildParams:    params,
		UpdatedAt:      timestampToString(row.UpdatedAt),
	}
}

// auditProjectJenkinsBinding records who changed the project's build target.
// The details carry the connection, the job and the parameter names, never the
// token and never a parameter value.
func (h *Handler) auditProjectJenkinsBinding(r *http.Request, q *db.Queries, project db.Project, member db.Member, action string, binding db.ProjectJenkinsBinding) error {
	paramNames := []string{}
	if params, err := decodeProjectJenkinsBuildParams(binding.BuildParams); err == nil {
		for _, param := range params {
			paramNames = append(paramNames, param.Name)
		}
	}
	details, _ := json.Marshal(map[string]any{
		"workspace_id":      uuidToString(project.WorkspaceID),
		"project_id":        uuidToString(project.ID),
		"connection_id":     uuidToString(binding.ConnectionID),
		"job":               binding.Job,
		"build_param_names": paramNames,
	})
	_, err := q.CreateActivity(r.Context(), db.CreateActivityParams{
		ID:          dbid.NewV7(),
		WorkspaceID: project.WorkspaceID,
		IssueID:     pgtype.UUID{}, // a build target is not tied to an issue
		ActorType:   pgtype.Text{String: "member", Valid: true},
		ActorID:     parseUUID(uuidToString(member.UserID)),
		Action:      action,
		Details:     details,
	})
	return err
}
