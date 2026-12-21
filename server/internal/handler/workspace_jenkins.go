package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/logger"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

// A workspace Jenkins connection is one Jenkins instance the workspace stores
// once: its URL, the user and the API token builds authenticate with. A project
// binds to a connection and names the job to build (project_jenkins.go), so a
// workspace that builds many projects on one Jenkins keeps one credential
// instead of one per project.
//
// The API token is write-only: it is stored sealed, no endpoint reads it back,
// and the job list endpoint is the one place the server spends it — calling the
// instance an admin configured to list the jobs a project can pick.

const (
	jenkinsConnectionActivityCreated = "jenkins_connection_created"
	jenkinsConnectionActivityUpdated = "jenkins_connection_updated"
	jenkinsConnectionActivityDeleted = "jenkins_connection_deleted"
)

const (
	maxJenkinsConnectionNameLength    = 120
	maxJenkinsConnectionURLLength     = 512
	maxJenkinsConnectionUserLength    = 128
	maxJenkinsConnectionTokenLength   = 8 << 10
	maxJenkinsConnectionsPerWorkspace = 20
)

// JenkinsConnectionSummary is one stored connection without its token. Projects
// counts the projects bound to it, so an admin sees what a delete would clear.
type JenkinsConnectionSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Username  string `json:"username"`
	HasToken  bool   `json:"has_token"`
	Projects  int64  `json:"projects"`
	UpdatedAt string `json:"updated_at"`
}

// JenkinsConnectionListResponse is the wire shape of the list endpoint.
type JenkinsConnectionListResponse struct {
	Connections []JenkinsConnectionSummary `json:"connections"`
}

// UpsertJenkinsConnectionRequest is the body of the write endpoints. An empty
// token on update keeps the stored one, so an admin can rename a connection
// without retyping a secret they cannot read back.
type UpsertJenkinsConnectionRequest struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Token    string `json:"token"`
}

// JenkinsJobListResponse is the wire shape of the job list endpoint. Names are
// Jenkins full names ("folder/job"), the same string a project stores.
type JenkinsJobListResponse struct {
	Jobs []string `json:"jobs"`
}

const (
	// The tree asks for three levels of folders; deeper nesting is not
	// expanded, and a job count cap keeps a huge instance bounded.
	jenkinsJobsTree          = "jobs[name,_class,jobs[name,_class,jobs[name,_class]]]"
	jenkinsJobFolderDepth    = 3
	maxJenkinsJobsPerList    = 500
	jenkinsJobsResponseLimit = 2 << 20
	jenkinsJobListTimeout    = 15 * time.Second
)

// authorizeJenkinsConnection enforces the per-request contract shared by the
// connection endpoints: a workspace owner/admin, acting as a human. The router
// already gates the group, and this repeats the check so the handler cannot be
// mounted somewhere looser by accident. It returns the workspace id and the
// acting member for the audit row.
func (h *Handler) authorizeJenkinsConnection(w http.ResponseWriter, r *http.Request) (pgtype.UUID, db.Member, bool) {
	workspaceID := workspaceIDFromURL(r, "id")
	wsUUID, ok := parseUUIDOrBadRequest(w, workspaceID, "workspace id")
	if !ok {
		return pgtype.UUID{}, db.Member{}, false
	}

	// An agent run must never read or rotate the credentials every other run
	// in the workspace starts with, not even when its backing member is an
	// owner.
	actorType, _ := h.resolveActor(r, requestUserID(r), workspaceID)
	if actsAsAgent(r, actorType) {
		writeError(w, http.StatusForbidden, "agents may not access Jenkins connection endpoints")
		return pgtype.UUID{}, db.Member{}, false
	}

	member, ok := h.requireWorkspaceRole(w, r, workspaceID, "not found", "owner", "admin")
	if !ok {
		return pgtype.UUID{}, db.Member{}, false
	}
	return wsUUID, member, true
}

// normalizeJenkinsConnectionURL returns the stored form of a connection URL, or
// the message that rejects it. Only an http(s) address with a host is accepted:
// the server itself calls it, so anything else is refused rather than stored.
func normalizeJenkinsConnectionURL(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "url is required"
	}
	if len(trimmed) > maxJenkinsConnectionURLLength {
		return "", "url is too long"
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", "url must be an http or https address"
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "url must not carry credentials, a query or a fragment"
	}
	return strings.TrimRight(trimmed, "/"), ""
}

func jenkinsConnectionSummary(row db.WorkspaceJenkinsConnection, projects int64) JenkinsConnectionSummary {
	return JenkinsConnectionSummary{
		ID:        uuidToString(row.ID),
		Name:      row.Name,
		URL:       row.Url,
		Username:  row.Username,
		HasToken:  jenkinsConnectionHasToken(row),
		Projects:  projects,
		UpdatedAt: timestampToString(row.UpdatedAt),
	}
}

// findJenkinsConnectionNameConflict reports whether another connection in the
// workspace already uses this name. Names are compared case-insensitively: the
// project page names a connection in a dropdown, and two entries that differ
// only by case would be indistinguishable there.
func findJenkinsConnectionNameConflict(rows []db.WorkspaceJenkinsConnection, name string, excludeID pgtype.UUID) bool {
	for _, row := range rows {
		if excludeID.Valid && uuidToString(row.ID) == uuidToString(excludeID) {
			continue
		}
		if strings.EqualFold(row.Name, name) {
			return true
		}
	}
	return false
}

// ListJenkinsConnections returns the workspace's connections and whether each
// has a token. No token is read, so listing is not a reveal.
func (h *Handler) ListJenkinsConnections(w http.ResponseWriter, r *http.Request) {
	wsUUID, _, ok := h.authorizeJenkinsConnection(w, r)
	if !ok {
		return
	}

	rows, err := h.Queries.ListJenkinsConnections(r.Context(), wsUUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list Jenkins connections")
		return
	}
	out := make([]JenkinsConnectionSummary, 0, len(rows))
	for _, row := range rows {
		projects, countErr := h.Queries.CountProjectJenkinsBindingsByConnection(r.Context(), db.CountProjectJenkinsBindingsByConnectionParams{
			WorkspaceID:  wsUUID,
			ConnectionID: row.ID,
		})
		if countErr != nil {
			writeError(w, http.StatusInternalServerError, "failed to count projects bound to a Jenkins connection")
			return
		}
		out = append(out, jenkinsConnectionSummary(row, projects))
	}
	writeJSON(w, http.StatusOK, JenkinsConnectionListResponse{Connections: out})
}

// decodeJenkinsConnectionRequest reads and validates the shared body of the
// create and update endpoints. requireToken is false on update, where a blank
// token keeps the stored one.
func decodeJenkinsConnectionRequest(w http.ResponseWriter, r *http.Request, requireToken bool) (UpsertJenkinsConnectionRequest, bool) {
	var req UpsertJenkinsConnectionRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	if dec.Decode(&req) != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return req, false
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Username = strings.TrimSpace(req.Username)
	req.Token = strings.TrimSpace(req.Token)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return req, false
	}
	if len(req.Name) > maxJenkinsConnectionNameLength {
		writeError(w, http.StatusBadRequest, "name is too long")
		return req, false
	}
	normalized, msg := normalizeJenkinsConnectionURL(req.URL)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return req, false
	}
	req.URL = normalized
	if req.Username == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return req, false
	}
	if len(req.Username) > maxJenkinsConnectionUserLength {
		writeError(w, http.StatusBadRequest, "username is too long")
		return req, false
	}
	if requireToken && req.Token == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return req, false
	}
	if len(req.Token) > maxJenkinsConnectionTokenLength {
		writeError(w, http.StatusBadRequest, "token is too long")
		return req, false
	}
	return req, true
}

// CreateJenkinsConnection stores one connection. The write and its audit row
// commit together: an audit outage must not leave an unaudited secret on disk.
func (h *Handler) CreateJenkinsConnection(w http.ResponseWriter, r *http.Request) {
	wsUUID, member, ok := h.authorizeJenkinsConnection(w, r)
	if !ok {
		return
	}
	req, ok := decodeJenkinsConnectionRequest(w, r, true)
	if !ok {
		return
	}

	rows, err := h.Queries.ListJenkinsConnections(r.Context(), wsUUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read Jenkins connections")
		return
	}
	if findJenkinsConnectionNameConflict(rows, req.Name, pgtype.UUID{}) {
		writeError(w, http.StatusConflict, "a Jenkins connection with this name already exists")
		return
	}
	if int64(len(rows)) >= maxJenkinsConnectionsPerWorkspace {
		writeError(w, http.StatusBadRequest, "this workspace already stores the maximum number of Jenkins connections")
		return
	}

	token, sealed, err := h.sealJenkinsConnectionToken(wsUUID, req.Token)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt the API token")
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		slog.Error("jenkins connection create: begin tx failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins connection")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	row, err := qtx.CreateJenkinsConnection(r.Context(), db.CreateJenkinsConnectionParams{
		ID:          dbid.NewV7(),
		WorkspaceID: wsUUID,
		Name:        req.Name,
		Url:         req.URL,
		Username:    req.Username,
		Token:       token,
		TokenSealed: sealed,
	})
	if err != nil {
		slog.Warn("create jenkins connection failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "name", req.Name)...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins connection")
		return
	}

	if err := h.auditJenkinsConnection(r, qtx, wsUUID, member, jenkinsConnectionActivityCreated, row); err != nil {
		slog.Error("jenkins_connection_created audit write failed; rolling back write",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(row.ID))...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the connection was not saved")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("jenkins connection create: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins connection")
		return
	}

	writeJSON(w, http.StatusCreated, jenkinsConnectionSummary(row, 0))
}

// UpdateJenkinsConnection edits one connection. A blank token keeps the stored
// one: the token is never read back, so an admin who only renames a connection
// cannot be asked to retype it.
func (h *Handler) UpdateJenkinsConnection(w http.ResponseWriter, r *http.Request) {
	wsUUID, member, ok := h.authorizeJenkinsConnection(w, r)
	if !ok {
		return
	}
	connectionUUID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "connectionId"), "connection id")
	if !ok {
		return
	}
	req, ok := decodeJenkinsConnectionRequest(w, r, false)
	if !ok {
		return
	}

	switch _, err := h.Queries.GetJenkinsConnection(r.Context(), db.GetJenkinsConnectionParams{
		ID:          connectionUUID,
		WorkspaceID: wsUUID,
	}); {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "Jenkins connection not found")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "failed to read the Jenkins connection")
		return
	}

	rows, err := h.Queries.ListJenkinsConnections(r.Context(), wsUUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read Jenkins connections")
		return
	}
	if findJenkinsConnectionNameConflict(rows, req.Name, connectionUUID) {
		writeError(w, http.StatusConflict, "a Jenkins connection with this name already exists")
		return
	}

	var token string
	var sealedBytes []byte
	if req.Token != "" {
		token, sealedBytes, err = h.sealJenkinsConnectionToken(wsUUID, req.Token)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to encrypt the API token")
			return
		}
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		slog.Error("jenkins connection update: begin tx failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins connection")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	row, err := qtx.UpdateJenkinsConnection(r.Context(), db.UpdateJenkinsConnectionParams{
		ID:          connectionUUID,
		WorkspaceID: wsUUID,
		Name:        req.Name,
		Url:         req.URL,
		Username:    req.Username,
	})
	if err != nil {
		slog.Warn("update jenkins connection failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins connection")
		return
	}
	if req.Token != "" {
		row, err = qtx.SetJenkinsConnectionToken(r.Context(), db.SetJenkinsConnectionTokenParams{
			ID:          connectionUUID,
			WorkspaceID: wsUUID,
			Token:       token,
			TokenSealed: sealedBytes,
		})
		if err != nil {
			slog.Warn("rotate jenkins connection token failed",
				append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
			writeError(w, http.StatusInternalServerError, "failed to save the API token")
			return
		}
	}

	if err := h.auditJenkinsConnection(r, qtx, wsUUID, member, jenkinsConnectionActivityUpdated, row); err != nil {
		slog.Error("jenkins_connection_updated audit write failed; rolling back write",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the connection was not saved")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("jenkins connection update: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
		writeError(w, http.StatusInternalServerError, "failed to save the Jenkins connection")
		return
	}

	projects, err := h.Queries.CountProjectJenkinsBindingsByConnection(r.Context(), db.CountProjectJenkinsBindingsByConnectionParams{
		WorkspaceID:  wsUUID,
		ConnectionID: connectionUUID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to count projects bound to the Jenkins connection")
		return
	}
	writeJSON(w, http.StatusOK, jenkinsConnectionSummary(row, projects))
}

// DeleteJenkinsConnection removes one connection together with the bindings
// that point at it: a binding left behind would name a connection no project
// can resolve, and the two deletes commit with the audit row.
func (h *Handler) DeleteJenkinsConnection(w http.ResponseWriter, r *http.Request) {
	wsUUID, member, ok := h.authorizeJenkinsConnection(w, r)
	if !ok {
		return
	}
	connectionUUID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "connectionId"), "connection id")
	if !ok {
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete the Jenkins connection")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)

	deleted, err := qtx.DeleteJenkinsConnection(r.Context(), db.DeleteJenkinsConnectionParams{
		ID:          connectionUUID,
		WorkspaceID: wsUUID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete the Jenkins connection")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "Jenkins connection not found")
		return
	}
	if _, err := qtx.DeleteProjectJenkinsBindingsByConnection(r.Context(), db.DeleteProjectJenkinsBindingsByConnectionParams{
		WorkspaceID:  wsUUID,
		ConnectionID: connectionUUID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete the Jenkins connection")
		return
	}

	if err := h.auditJenkinsConnection(r, qtx, wsUUID, member, jenkinsConnectionActivityDeleted, db.WorkspaceJenkinsConnection{
		ID:          connectionUUID,
		WorkspaceID: wsUUID,
	}); err != nil {
		slog.Error("jenkins_connection_deleted audit write failed; rolling back delete",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
		writeError(w, http.StatusInternalServerError, "audit log write failed; the connection was not deleted")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("jenkins connection delete: tx commit failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
		writeError(w, http.StatusInternalServerError, "failed to delete the Jenkins connection")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListJenkinsConnectionJobs asks the stored instance for the jobs a project can
// bind to. The token is spent here and never leaves the server: only job names
// come back.
func (h *Handler) ListJenkinsConnectionJobs(w http.ResponseWriter, r *http.Request) {
	wsUUID, _, ok := h.authorizeJenkinsConnection(w, r)
	if !ok {
		return
	}
	connectionUUID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "connectionId"), "connection id")
	if !ok {
		return
	}

	row, err := h.Queries.GetJenkinsConnection(r.Context(), db.GetJenkinsConnectionParams{
		ID:          connectionUUID,
		WorkspaceID: wsUUID,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "Jenkins connection not found")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "failed to read the Jenkins connection")
		return
	}
	token, err := h.jenkinsConnectionToken(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the API token")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), jenkinsJobListTimeout)
	defer cancel()
	jobs, err := fetchJenkinsJobs(ctx, row.Url, row.Username, token)
	if err != nil {
		slog.Warn("jenkins job list failed",
			append(logger.RequestAttrs(r), "error", err, "workspace_id", uuidToString(wsUUID), "connection_id", uuidToString(connectionUUID))...)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, JenkinsJobListResponse{Jobs: jobs})
}

// jenkinsJobNode is one entry of a Jenkins /api/json tree: a job, or a folder
// whose jobs sit in the nested list.
type jenkinsJobNode struct {
	Name  string           `json:"name"`
	Class string           `json:"_class"`
	Jobs  []jenkinsJobNode `json:"jobs"`
}

// fetchJenkinsJobs lists the jobs of one instance as Jenkins full names
// ("folder/job"). Redirects are not followed: the admin configured this
// address, and a redirect would move the token to a host they did not name.
func fetchJenkinsJobs(ctx context.Context, baseURL, username, token string) ([]string, error) {
	client := &http.Client{
		Timeout:       jenkinsJobListTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/json?tree="+url.QueryEscape(jenkinsJobsTree), nil)
	if err != nil {
		return nil, errors.New("invalid Jenkins job list request")
	}
	req.SetBasicAuth(username, token)
	req.Header.Set("Accept", "application/json")

	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("could not reach the Jenkins instance")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Jenkins returned HTTP %d", res.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(res.Body, jenkinsJobsResponseLimit+1))
	if err != nil || len(raw) > jenkinsJobsResponseLimit {
		return nil, errors.New("invalid Jenkins job list response")
	}
	var root struct {
		Jobs []jenkinsJobNode `json:"jobs"`
	}
	if json.Unmarshal(raw, &root) != nil {
		return nil, errors.New("invalid Jenkins job list response")
	}

	jobs := make([]string, 0, len(root.Jobs))
	appendJenkinsJobNames(&jobs, "", root.Jobs, 0)
	sort.Strings(jobs)
	return jobs, nil
}

// appendJenkinsJobNames flattens the tree into full job names, expanding
// folders up to jenkinsJobFolderDepth and stopping at the job cap. A folder is
// never listed as a job itself.
func appendJenkinsJobNames(out *[]string, prefix string, nodes []jenkinsJobNode, depth int) {
	for _, node := range nodes {
		if len(*out) >= maxJenkinsJobsPerList {
			return
		}
		name := strings.TrimSpace(node.Name)
		if name == "" {
			continue
		}
		full := prefix + name
		isFolder := strings.Contains(node.Class, "Folder")
		switch {
		case isFolder || len(node.Jobs) > 0:
			if depth < jenkinsJobFolderDepth {
				appendJenkinsJobNames(out, full+"/", node.Jobs, depth+1)
			}
		default:
			*out = append(*out, full)
		}
	}
}

// auditJenkinsConnection records who touched which connection. The details
// carry the connection id and name, never the token.
func (h *Handler) auditJenkinsConnection(r *http.Request, q *db.Queries, workspaceID pgtype.UUID, member db.Member, action string, row db.WorkspaceJenkinsConnection) error {
	details, _ := json.Marshal(map[string]any{
		"workspace_id":  uuidToString(workspaceID),
		"connection_id": uuidToString(row.ID),
		"name":          row.Name,
	})
	_, err := q.CreateActivity(r.Context(), db.CreateActivityParams{
		ID:          dbid.NewV7(),
		WorkspaceID: workspaceID,
		IssueID:     pgtype.UUID{}, // connections are not tied to an issue
		ActorType:   pgtype.Text{String: "member", Valid: true},
		ActorID:     parseUUID(uuidToString(member.UserID)),
		Action:      action,
		Details:     details,
	})
	return err
}
