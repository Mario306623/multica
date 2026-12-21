package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
)

// Project credentials decide whether a workflow step builds, so the tests here
// care about three things above all: a key outside the readable set never
// travels back out, only a workspace owner/admin acting as a human can read or
// rotate one, and a claim on the project either carries the project's own
// variables or fails — never silently runs without them.

const projectCredentialTestPrefix = "PC_TEST_"

// createProjectCredentialTestProject inserts a project and makes sure its
// credential rows go away with it. project_credential has no foreign key
// (repo rule), so the rows would otherwise outlive the project fixture.
func createProjectCredentialTestProject(t *testing.T, title string) string {
	t.Helper()
	projectID := dbfx.Project(t, title)
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM project_credential WHERE project_id = $1`, projectID)
	})
	return projectID
}

func projectCredentialRequest(userID, method, path string, body any, params ...string) *http.Request {
	return withURLParams(newRequestAs(userID, method, path, body), params...)
}

func putProjectCredential(t *testing.T, userID, projectID, key, value string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	testHandler.UpsertProjectCredential(w, projectCredentialRequest(
		userID, http.MethodPut,
		"/api/projects/"+projectID+"/credentials/"+key,
		map[string]any{"value": value},
		"id", projectID, "key", key))
	return w
}

func storedProjectCredential(t *testing.T, projectID, key string) (string, []byte) {
	t.Helper()
	var plain string
	var sealed []byte
	if err := testPool.QueryRow(context.Background(),
		`SELECT value, value_sealed FROM project_credential WHERE project_id = $1 AND key = $2`,
		projectID, key).Scan(&plain, &sealed); err != nil {
		t.Fatalf("read stored project credential: %v", err)
	}
	return plain, sealed
}

func countProjectCredentialAudit(t *testing.T, action, projectID, key string) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(), `
		SELECT count(*) FROM activity_log
		WHERE workspace_id = $1 AND action = $2
		  AND details->>'project_id' = $3 AND details->>'key' = $4
	`, testWorkspaceID, action, projectID, key).Scan(&n); err != nil {
		t.Fatalf("count %s audit rows: %v", action, err)
	}
	return n
}

func TestProjectCredentials_ListHidesValuesAndSealsAtRest(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x23)

	projectID := createProjectCredentialTestProject(t, "Project credential list")
	const key, secret = projectCredentialTestPrefix + "JENKINS_API_TOKEN", "jenkins-token-0001"

	w := putProjectCredential(t, testUserID, projectID, key, secret)
	if w.Code != http.StatusOK {
		t.Fatalf("upsert: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Fatalf("upsert response must not echo the value: %s", w.Body.String())
	}

	// At rest the value is sealed: the plaintext column carries the
	// placeholder and the ciphertext does not contain the secret.
	plain, sealed := storedProjectCredential(t, projectID, key)
	if plain != "" {
		t.Errorf("plaintext column = %q; want the placeholder", plain)
	}
	if len(sealed) == 0 {
		t.Fatal("sealed column is empty")
	}
	assertNoPlaintext(t, "sealed column", sealed, secret)

	w = httptest.NewRecorder()
	testHandler.ListProjectCredentials(w, projectCredentialRequest(
		testUserID, http.MethodGet, "/api/projects/"+projectID+"/credentials", nil,
		"id", projectID))
	if w.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Fatalf("list response must not carry the value: %s", w.Body.String())
	}
	var list ProjectCredentialListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	var found bool
	for _, credential := range list.Credentials {
		if credential.Key != key {
			continue
		}
		found = true
		if !credential.HasValue {
			t.Error("has_value must be true for a stored credential")
		}
		if credential.Value != "" {
			t.Errorf("list carries the value of a key outside the readable set: %q", credential.Value)
		}
	}
	if !found {
		t.Fatalf("list does not contain %s: %+v", key, list.Credentials)
	}
}

// The list reports the build target in the clear so an admin can check it
// without retyping it, and nothing else: the API token keeps its value sealed.
func TestProjectCredentials_ListReturnsReadableKeysOnly(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x24)

	projectID := createProjectCredentialTestProject(t, "Project credential readable keys")
	const (
		urlKey, urlValue     = "JENKINS_URL", "https://jenkins.example.com"
		tokenKey, tokenValue = "JENKINS_API_TOKEN", "jenkins-token-0002"
	)
	for _, seed := range []struct{ key, value string }{
		{urlKey, urlValue},
		{tokenKey, tokenValue},
	} {
		if w := putProjectCredential(t, testUserID, projectID, seed.key, seed.value); w.Code != http.StatusOK {
			t.Fatalf("seed %s: expected 200, got %d: %s", seed.key, w.Code, w.Body.String())
		}
	}

	w := httptest.NewRecorder()
	testHandler.ListProjectCredentials(w, projectCredentialRequest(
		testUserID, http.MethodGet, "/api/projects/"+projectID+"/credentials", nil,
		"id", projectID))
	if w.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), tokenValue) {
		t.Fatalf("list response must not carry the token: %s", w.Body.String())
	}

	var list ProjectCredentialListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	values := map[string]string{}
	for _, credential := range list.Credentials {
		values[credential.Key] = credential.Value
	}
	if got := values[urlKey]; got != urlValue {
		t.Errorf("list %s = %q; want the stored value %q", urlKey, got, urlValue)
	}
	if got := values[tokenKey]; got != "" {
		t.Errorf("list %s = %q; want no value", tokenKey, got)
	}
}

func TestProjectCredentials_RotateAndDeleteAreAudited(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	projectID := createProjectCredentialTestProject(t, "Project credential rotation")
	const key = projectCredentialTestPrefix + "JENKINS_USER"

	for _, value := range []string{"first-value-0001", "rotated-value-0002"} {
		if w := putProjectCredential(t, testUserID, projectID, key, value); w.Code != http.StatusOK {
			t.Fatalf("upsert %q: expected 200, got %d: %s", value, w.Code, w.Body.String())
		}
	}

	if updated := countProjectCredentialAudit(t, projectCredentialActivityUpdated, projectID, key); updated != 2 {
		t.Errorf("%s rows = %d; want one per write", projectCredentialActivityUpdated, updated)
	}
	var details string
	if err := testPool.QueryRow(context.Background(), `
		SELECT details::text FROM activity_log
		WHERE workspace_id = $1 AND action = $2 AND details->>'project_id' = $3
		ORDER BY created_at DESC LIMIT 1
	`, testWorkspaceID, projectCredentialActivityUpdated, projectID).Scan(&details); err != nil {
		t.Fatalf("read audit details: %v", err)
	}
	for _, value := range []string{"first-value-0001", "rotated-value-0002"} {
		if strings.Contains(details, value) {
			t.Errorf("audit details must not contain the value, got: %s", details)
		}
	}

	// A rotation replaces the stored value rather than adding a second row.
	var rows int
	if err := testPool.QueryRow(context.Background(),
		`SELECT count(*) FROM project_credential WHERE project_id = $1`, projectID).Scan(&rows); err != nil {
		t.Fatalf("count credential rows: %v", err)
	}
	if rows != 1 {
		t.Fatalf("credential rows = %d; want one row per key", rows)
	}

	w := httptest.NewRecorder()
	testHandler.DeleteProjectCredential(w, projectCredentialRequest(
		testUserID, http.MethodDelete, "/api/projects/"+projectID+"/credentials/"+key, nil,
		"id", projectID, "key", key))
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d: %s", w.Code, w.Body.String())
	}

	var remaining int
	if err := testPool.QueryRow(context.Background(),
		`SELECT count(*) FROM project_credential WHERE project_id = $1 AND key = $2`,
		projectID, key).Scan(&remaining); err != nil {
		t.Fatalf("count remaining rows: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("credential still stored after delete: %d rows", remaining)
	}
	if deleted := countProjectCredentialAudit(t, projectCredentialActivityDeleted, projectID, key); deleted != 1 {
		t.Errorf("%s rows = %d; want 1", projectCredentialActivityDeleted, deleted)
	}

	// A second delete has nothing to remove and must say so rather than
	// writing an audit row for a credential that was never there.
	w = httptest.NewRecorder()
	testHandler.DeleteProjectCredential(w, projectCredentialRequest(
		testUserID, http.MethodDelete, "/api/projects/"+projectID+"/credentials/"+key, nil,
		"id", projectID, "key", key))
	if w.Code != http.StatusNotFound {
		t.Fatalf("second delete: expected 404, got %d: %s", w.Code, w.Body.String())
	}
	if deleted := countProjectCredentialAudit(t, projectCredentialActivityDeleted, projectID, key); deleted != 1 {
		t.Errorf("%s rows = %d after a delete that found nothing; want 1", projectCredentialActivityDeleted, deleted)
	}
}

func TestProjectCredentials_RejectsInvalidWrites(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()

	projectID := createProjectCredentialTestProject(t, "Project credential validation")
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{"key starts with a digit", "1BAD", "v"},
		{"key contains a dash", "BAD-KEY", "v"},
		{"key too long", strings.Repeat("A", maxProjectCredentialKeyLength+1), "v"},
		{"empty value", projectCredentialTestPrefix + "EMPTY", ""},
		{"value too long", projectCredentialTestPrefix + "BIG", strings.Repeat("x", maxProjectCredentialValueLength+1)},
		// The daemon drops these names when it layers env onto a child
		// process, so accepting one would look saved and never arrive.
		{"reserved MULTICA_ prefix", "MULTICA_API_TOKEN", "v"},
		{"reserved PATH", "PATH", "v"},
		{"reserved HOME", "HOME", "v"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := putProjectCredential(t, testUserID, projectID, tc.key, tc.value)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			var stored int
			if err := testPool.QueryRow(ctx,
				`SELECT count(*) FROM project_credential WHERE project_id = $1 AND key = $2`,
				projectID, tc.key).Scan(&stored); err != nil {
				t.Fatalf("count stored rows: %v", err)
			}
			if stored != 0 {
				t.Fatalf("a rejected write stored %d rows", stored)
			}
		})
	}
}

func TestProjectCredentials_PlainMemberForbidden(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	projectID := createProjectCredentialTestProject(t, "Project credential roles")
	const key = projectCredentialTestPrefix + "MEMBER_TARGET"
	if w := putProjectCredential(t, testUserID, projectID, key, "owner-only-value"); w.Code != http.StatusOK {
		t.Fatalf("seed as owner: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	memberID := createPermissionTestMember(t, "pc-test-member@multica.test")

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		params []string
		fn     func(http.ResponseWriter, *http.Request)
	}{
		{"list", http.MethodGet, "/api/projects/" + projectID + "/credentials", nil,
			[]string{"id", projectID}, testHandler.ListProjectCredentials},
		{"upsert", http.MethodPut, "/api/projects/" + projectID + "/credentials/" + key,
			map[string]any{"value": "stolen"}, []string{"id", projectID, "key", key},
			testHandler.UpsertProjectCredential},
		{"delete", http.MethodDelete, "/api/projects/" + projectID + "/credentials/" + key, nil,
			[]string{"id", projectID, "key", key}, testHandler.DeleteProjectCredential},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.fn(w, projectCredentialRequest(memberID, tc.method, tc.path, tc.body, tc.params...))
			if w.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for a plain member, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

// An agent run must never read or rotate the credentials every other run on
// this project starts with, not even when its backing human is an owner.
func TestProjectCredentials_AgentActorForbidden(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	projectID := createProjectCredentialTestProject(t, "Project credential actor")
	const key = projectCredentialTestPrefix + "AGENT_TARGET"
	if w := putProjectCredential(t, testUserID, projectID, key, "owner-only-value"); w.Code != http.StatusOK {
		t.Fatalf("seed as owner: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	hostAgentID := createHandlerTestAgent(t, "pc-actor-host-agent", nil)
	hostTaskID := createHandlerTestTaskForAgent(t, hostAgentID)

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		params []string
		fn     func(http.ResponseWriter, *http.Request)
	}{
		{"list", http.MethodGet, "/api/projects/" + projectID + "/credentials", nil,
			[]string{"id", projectID}, testHandler.ListProjectCredentials},
		{"upsert", http.MethodPut, "/api/projects/" + projectID + "/credentials/" + key,
			map[string]any{"value": "exfiltrated"}, []string{"id", projectID, "key", key},
			testHandler.UpsertProjectCredential},
		{"delete", http.MethodDelete, "/api/projects/" + projectID + "/credentials/" + key, nil,
			[]string{"id", projectID, "key", key}, testHandler.DeleteProjectCredential},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := projectCredentialRequest(testUserID, tc.method, tc.path, tc.body, tc.params...)
			req.Header.Set("X-Agent-ID", hostAgentID)
			req.Header.Set("X-Task-ID", hostTaskID)
			w := httptest.NewRecorder()
			tc.fn(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("expected 403 from an agent actor, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestProjectCredentials_ProjectCap(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()

	projectID := createProjectCredentialTestProject(t, "Project credential cap")
	if _, err := testPool.Exec(ctx, `
		INSERT INTO project_credential (project_id, workspace_id, key, value)
		SELECT $1, $2, $3 || g, 'v' FROM generate_series(1, $4) g
	`, projectID, testWorkspaceID, projectCredentialTestPrefix+"CAP_", maxProjectCredentialsPerProject); err != nil {
		t.Fatalf("seed the project cap: %v", err)
	}

	// Rotating an existing key stays allowed at the cap; only a new key is
	// refused, so an admin can still fix a wrong value.
	if w := putProjectCredential(t, testUserID, projectID, projectCredentialTestPrefix+"CAP_1", "rotated"); w.Code != http.StatusOK {
		t.Fatalf("rotate at the cap: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	w := putProjectCredential(t, testUserID, projectID, projectCredentialTestPrefix+"CAP_OVERFLOW", "one-too-many")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("new key at the cap: expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// A project id from another workspace must read as "no such project" rather
// than exposing that the project exists.
func TestProjectCredentials_ProjectInAnotherWorkspaceNotFound(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	_, foreignProjectID := foreignWorkspaceWithProject(t, "foreign-project-credential-ws", "FPC")
	const key = projectCredentialTestPrefix + "FOREIGN"

	w := putProjectCredential(t, testUserID, foreignProjectID, key, "value")
	if w.Code != http.StatusNotFound {
		t.Fatalf("write to a foreign project: expected 404, got %d: %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	testHandler.ListProjectCredentials(w, projectCredentialRequest(
		testUserID, http.MethodGet, "/api/projects/"+foreignProjectID+"/credentials", nil,
		"id", foreignProjectID))
	if w.Code != http.StatusNotFound {
		t.Fatalf("list a foreign project: expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// The claim hands the agent the project's own variables, and they win over
// both the agent's custom_env and the workspace credentials layered under it:
// they are this project's settings, while the other two are shared by every
// project the agent and the workspace run on.
func TestProjectCredentials_ClaimLayersProjectEnvOverAgentAndWorkspace(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x2a)

	projectID := createProjectCredentialTestProject(t, "Project credential claim")
	const (
		sharedKey      = projectCredentialTestPrefix + "JENKINS_URL"
		projectValue   = "https://jenkins.project.example"
		agentValue     = "https://jenkins.agent.example"
		workspaceValue = "https://jenkins.workspace.example"
		agentOnlyKey   = projectCredentialTestPrefix + "AGENT_ONLY"
		agentOnlyValue = "kept"
	)

	if w := putProjectCredential(t, testUserID, projectID, sharedKey, projectValue); w.Code != http.StatusOK {
		t.Fatalf("seed project credential: %d %s", w.Code, w.Body.String())
	}
	cleanupWorkspaceCredentialKeys(t, sharedKey)
	if w := putWorkspaceCredential(t, testUserID, sharedKey, workspaceValue); w.Code != http.StatusOK {
		t.Fatalf("seed workspace credential: %d %s", w.Code, w.Body.String())
	}

	agentEnv, err := json.Marshal(map[string]string{sharedKey: agentValue, agentOnlyKey: agentOnlyValue})
	if err != nil {
		t.Fatal(err)
	}
	runtimeID := dbfx.Runtime(t, "project credential claim runtime")
	agentID := dbfx.Agent(t, "project credential claim agent", runtimeID, testutil.Cols{
		"custom_args": testutil.Raw("'[]'::jsonb"),
	})
	dbfx.Exec(t, `UPDATE agent SET custom_env = $1::jsonb WHERE id = $2`, agentEnv, agentID)
	issueID := dbfx.Issue(t, "issue in a project with credentials", testutil.Cols{
		"project_id": projectID,
		"priority":   "medium",
		"number":     88401,
	})
	dbfx.Task(t, agentID, testutil.Cols{"runtime_id": runtimeID, "issue_id": issueID})

	req := withURLParam(newOwnerDaemonRequest(http.MethodPost,
		"/api/daemon/runtimes/"+runtimeID+"/claim", nil), "runtimeId", runtimeID)
	w := testutil.Call(t, testHandler.ClaimTaskByRuntime, req).Want(http.StatusOK)

	var resp struct {
		Task *struct {
			Agent *TaskAgentData `json:"agent"`
		} `json:"task"`
	}
	w.JSON(&resp)
	if resp.Task == nil || resp.Task.Agent == nil {
		t.Fatalf("claim delivered no task: %s", w.Text())
	}
	if got := resp.Task.Agent.CustomEnv[sharedKey]; got != projectValue {
		t.Errorf("claim env %s = %q; want the project's value %q", sharedKey, got, projectValue)
	}
	if got := resp.Task.Agent.CustomEnv[agentOnlyKey]; got != agentOnlyValue {
		t.Errorf("claim env %s = %q; want the agent's own value preserved", agentOnlyKey, got)
	}
}

// A project that stores no credential adds nothing: the agent keeps whatever
// it runs with today, which is what lets a step read "nothing configured" and
// skip a build.
func TestProjectCredentials_ClaimWithoutProjectCredentialsKeepsAgentEnv(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}

	projectID := createProjectCredentialTestProject(t, "Project without credentials")
	projectCtx, err := testHandler.resolveClaimProjectContext(
		context.Background(), parseUUID(projectID), parseUUID(testWorkspaceID))
	if err != nil {
		t.Fatalf("resolve claim project context: %v", err)
	}
	if len(projectCtx.Credentials) != 0 {
		t.Fatalf("credentials = %+v; want none", projectCtx.Credentials)
	}

	resp := AgentTaskResponse{Agent: &TaskAgentData{CustomEnv: map[string]string{"AGENT_ONLY": "kept"}}}
	projectCtx.applyTo(&resp)
	if len(resp.Agent.CustomEnv) != 1 || resp.Agent.CustomEnv["AGENT_ONLY"] != "kept" {
		t.Fatalf("agent env = %+v; want it untouched", resp.Agent.CustomEnv)
	}
}

// A credential this replica cannot open must fail the claim context rather
// than degrade into "nothing configured": the step would then skip a build the
// project asked for.
func TestProjectCredentials_ClaimFailsClosedOnUnreadableValue(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}

	projectID := createProjectCredentialTestProject(t, "Project credential wrong key")
	const key = projectCredentialTestPrefix + "SEALED"

	enableAgentSecretsForTest(t, 0x2b)
	if w := putProjectCredential(t, testUserID, projectID, key, "sealed-value-0001"); w.Code != http.StatusOK {
		t.Fatalf("seed project credential: %d %s", w.Code, w.Body.String())
	}
	if _, sealed := storedProjectCredential(t, projectID, key); len(sealed) == 0 {
		t.Fatal("seeded credential was not sealed")
	}

	enableAgentSecretsForTest(t, 0x2c)
	if _, err := testHandler.resolveClaimProjectContext(
		context.Background(), parseUUID(projectID), parseUUID(testWorkspaceID)); err == nil {
		t.Fatal("expected the claim context to fail when a project credential cannot be opened")
	}
}

// Deleting a workspace must take its projects' secrets with it: a surviving
// row would still be injected into a run if the project id were ever reused.
func TestDeleteWorkspace_PurgesProjectCredentials(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	const slug = "handler-tests-delete-project-credential"
	_, _ = testPool.Exec(ctx, `DELETE FROM workspace WHERE slug = $1`, slug)
	var wsID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO workspace (name, slug, description) VALUES ('Project Credential Teardown', $1, '') RETURNING id
	`, slug).Scan(&wsID); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM project_credential WHERE workspace_id = $1`, wsID)
		testPool.Exec(context.Background(), `DELETE FROM workspace WHERE id = $1`, wsID)
	})
	if _, err := testPool.Exec(ctx,
		`INSERT INTO member (workspace_id, user_id, role) VALUES ($1, $2, 'owner')`, wsID, testUserID); err != nil {
		t.Fatalf("create owner member: %v", err)
	}

	projectID := dbfx.Project(t, "Teardown project", testutil.Cols{"workspace_id": wsID})
	if _, err := testPool.Exec(ctx, `
		INSERT INTO project_credential (project_id, workspace_id, key, value) VALUES ($1, $2, $3, 'v')
	`, projectID, wsID, projectCredentialTestPrefix+"TEARDOWN"); err != nil {
		t.Fatalf("seed project credential: %v", err)
	}

	w := httptest.NewRecorder()
	testHandler.DeleteWorkspace(w, withURLParam(
		newRequest(http.MethodDelete, "/api/workspaces/"+wsID, nil), "id", wsID))
	if w.Code != http.StatusNoContent {
		t.Fatalf("DeleteWorkspace: expected 204, got %d: %s", w.Code, w.Body.String())
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM project_credential WHERE workspace_id = $1`, wsID); n != 0 {
		t.Fatalf("workspace teardown left %d project credential rows", n)
	}
}
