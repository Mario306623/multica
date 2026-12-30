package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
)

// A project's Jenkins binding decides whether a workflow step builds, so the
// tests here care about three things above all: only a workspace owner/admin
// acting as a human can read or change one, a binding may only name a connection
// inside the project's own workspace, and a claim on a bound project either
// carries that connection's JENKINS_* settings or fails — never silently runs
// without them.

const (
	projectJenkinsTestURL   = "https://jenkins.binding.example"
	projectJenkinsTestUser  = "ci-user"
	projectJenkinsTestToken = "jenkins-token-0001"
	projectJenkinsTestJob   = "folder/build"
)

// createJenkinsConnectionInWorkspace stores one connection through the endpoint
// an admin uses and returns its id. The acting user must be an owner/admin of
// that workspace.
func createJenkinsConnectionInWorkspace(t *testing.T, workspaceID, name, url, username, token string) string {
	t.Helper()
	w := httptest.NewRecorder()
	testHandler.CreateJenkinsConnection(w, withURLParam(
		newRequestAs(testUserID, http.MethodPost,
			"/api/workspaces/"+workspaceID+"/jenkins/connections",
			UpsertJenkinsConnectionRequest{
				Name:     name,
				URL:      url,
				Username: username,
				Token:    token,
			}), "id", workspaceID))
	if w.Code != http.StatusCreated {
		t.Fatalf("create Jenkins connection: expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var summary JenkinsConnectionSummary
	if err := json.Unmarshal(w.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode Jenkins connection: %v", err)
	}
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM project_jenkins_binding WHERE connection_id = $1`, summary.ID)
		testPool.Exec(context.Background(), `DELETE FROM workspace_jenkins_connection WHERE id = $1`, summary.ID)
	})
	return summary.ID
}

func createJenkinsConnectionForTest(t *testing.T, name string) string {
	t.Helper()
	return createJenkinsConnectionInWorkspace(t, testWorkspaceID, name,
		projectJenkinsTestURL, projectJenkinsTestUser, projectJenkinsTestToken)
}

// createForeignJenkinsConnection stores a connection in another workspace and
// returns its id, so a binding can be pointed at an instance this project must
// not build through.
func createForeignJenkinsConnection(t *testing.T, slug, prefix, name string) string {
	t.Helper()
	foreignWorkspaceID, _ := foreignWorkspaceWithProject(t, slug, prefix)
	if _, err := testPool.Exec(context.Background(),
		`INSERT INTO member (workspace_id, user_id, role) VALUES ($1, $2, 'owner')`,
		foreignWorkspaceID, testUserID); err != nil {
		t.Fatalf("add foreign workspace owner: %v", err)
	}
	t.Cleanup(func() {
		testPool.Exec(context.Background(),
			`DELETE FROM member WHERE workspace_id = $1 AND user_id = $2`, foreignWorkspaceID, testUserID)
	})
	return createJenkinsConnectionInWorkspace(t, foreignWorkspaceID, name,
		"https://jenkins.foreign.example", "foreign-user", "foreign-token-0001")
}

// createProjectJenkinsTestProject inserts a project and makes sure its binding
// rows go away with it. project_jenkins_binding has no foreign key (repo rule),
// so the row would otherwise outlive the project fixture.
func createProjectJenkinsTestProject(t *testing.T, title string) string {
	t.Helper()
	projectID := dbfx.Project(t, title)
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM project_jenkins_binding WHERE project_id = $1`, projectID)
		testPool.Exec(context.Background(), `DELETE FROM project_jenkins_daily_sequence WHERE project_id = $1`, projectID)
	})
	return projectID
}

func projectJenkinsRequest(userID, method, path string, body any, params ...string) *http.Request {
	return withURLParams(newRequestAs(userID, method, path, body), params...)
}

func putProjectJenkinsBinding(t *testing.T, userID, projectID, connectionID, job string) *httptest.ResponseRecorder {
	t.Helper()
	return putProjectJenkinsBindingWithParams(t, userID, projectID, connectionID, job, nil)
}

func putProjectJenkinsBindingWithParams(t *testing.T, userID, projectID, connectionID, job string, buildParams []ProjectJenkinsBuildParam) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	testHandler.PutProjectJenkinsBinding(w, projectJenkinsRequest(
		userID, http.MethodPut, "/api/projects/"+projectID+"/jenkins",
		map[string]any{"connection_id": connectionID, "job": job, "build_params": buildParams},
		"id", projectID))
	return w
}

// The parameters are stored as written and read back unchanged: only a claim
// resolves the daily build number inside a value, so the editor always shows
// what an admin typed.
func TestProjectJenkinsBinding_BuildParamsRoundTrip(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x35)

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins build params")
	connectionID := createJenkinsConnectionForTest(t, "Build params connection")

	params := []ProjectJenkinsBuildParam{
		{Name: "SEQ", Value: "{{daily_seq}}"},
		{Name: "BRANCH", Value: "preview"},
	}
	w := putProjectJenkinsBindingWithParams(t, testUserID, projectID, connectionID, projectJenkinsTestJob, params)
	if w.Code != http.StatusOK {
		t.Fatalf("put: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var put ProjectJenkinsBindingResponse
	if err := json.Unmarshal(w.Body.Bytes(), &put); err != nil {
		t.Fatalf("decode put: %v", err)
	}
	if put.Binding == nil || len(put.Binding.BuildParams) != len(params) {
		t.Fatalf("put binding = %+v; want %d build params", put.Binding, len(params))
	}
	for i, param := range params {
		if put.Binding.BuildParams[i] != param {
			t.Errorf("put build param %d = %+v; want %+v", i, put.Binding.BuildParams[i], param)
		}
	}

	// A binding written without parameters reads as a job that takes none, not
	// as a malformed row.
	if w := putProjectJenkinsBinding(t, testUserID, projectID, connectionID, projectJenkinsTestJob); w.Code != http.StatusOK {
		t.Fatalf("put without params: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	testHandler.GetProjectJenkinsBinding(w, projectJenkinsRequest(
		testUserID, http.MethodGet, "/api/projects/"+projectID+"/jenkins", nil, "id", projectID))
	if w.Code != http.StatusOK {
		t.Fatalf("get: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var get ProjectJenkinsBindingResponse
	if err := json.Unmarshal(w.Body.Bytes(), &get); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if get.Binding == nil || get.Binding.BuildParams == nil || len(get.Binding.BuildParams) != 0 {
		t.Fatalf("get binding = %+v; want an empty parameter list", get.Binding)
	}
}

// A parameter list a job could not be triggered with is rejected before the
// binding is written, so a claim never has to render one.
func TestProjectJenkinsBinding_RejectsInvalidBuildParams(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins build param validation")
	connectionID := createJenkinsConnectionForTest(t, "Build param validation connection")

	tooMany := make([]ProjectJenkinsBuildParam, maxProjectJenkinsBuildParams+1)
	for i := range tooMany {
		tooMany[i] = ProjectJenkinsBuildParam{Name: fmt.Sprintf("P%d", i), Value: "x"}
	}

	cases := []struct {
		name   string
		params []ProjectJenkinsBuildParam
	}{
		{"missing name", []ProjectJenkinsBuildParam{{Name: " ", Value: "x"}}},
		{"name a job cannot address", []ProjectJenkinsBuildParam{{Name: "1SEQ", Value: "x"}}},
		{"name too long", []ProjectJenkinsBuildParam{{Name: strings.Repeat("a", maxProjectJenkinsParamNameLength+1), Value: "x"}}},
		{"duplicate name", []ProjectJenkinsBuildParam{{Name: "SEQ", Value: "01"}, {Name: "SEQ", Value: "02"}}},
		{"value with a control character", []ProjectJenkinsBuildParam{{Name: "SEQ", Value: "01\n02"}}},
		{"value too long", []ProjectJenkinsBuildParam{{Name: "SEQ", Value: strings.Repeat("a", maxProjectJenkinsParamValueLength+1)}}},
		{"too many parameters", tooMany},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := putProjectJenkinsBindingWithParams(t, testUserID, projectID, connectionID, projectJenkinsTestJob, tc.params)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			if n := dbfx.Count(t, `SELECT count(*) FROM project_jenkins_binding WHERE project_id = $1`, projectID); n != 0 {
				t.Fatalf("a rejected write stored %d bindings", n)
			}
		})
	}
}

// A claim renders the stored parameters into the query string the step appends
// to /buildWithParameters, and a value carrying {{daily_seq}} becomes the day's
// next build number: the number names the artifact, so a second claim on the
// same day must not reuse the first one.
func TestProjectJenkinsBinding_ClaimRendersBuildParams(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x36)

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins claim params")
	connectionID := createJenkinsConnectionForTest(t, "Claim params connection")
	params := []ProjectJenkinsBuildParam{
		{Name: "SEQ", Value: "{{daily_seq}}"},
		{Name: "BRANCH", Value: "preview"},
	}
	if w := putProjectJenkinsBindingWithParams(t, testUserID, projectID, connectionID, projectJenkinsTestJob, params); w.Code != http.StatusOK {
		t.Fatalf("seed binding: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	for _, want := range []string{"SEQ=01&BRANCH=preview", "SEQ=02&BRANCH=preview"} {
		projectCtx, err := testHandler.resolveClaimProjectContext(
			context.Background(), parseUUID(projectID), parseUUID(testWorkspaceID))
		if err != nil {
			t.Fatalf("resolve claim project context: %v", err)
		}
		if got := projectCtx.JenkinsEnv["JENKINS_BUILD_PARAMS"]; got != want {
			t.Fatalf("JENKINS_BUILD_PARAMS = %q; want %q", got, want)
		}
	}

	// A job that takes no parameters is triggered through /build, so it gets no
	// query string to append rather than an empty one.
	if w := putProjectJenkinsBinding(t, testUserID, projectID, connectionID, projectJenkinsTestJob); w.Code != http.StatusOK {
		t.Fatalf("clear params: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	projectCtx, err := testHandler.resolveClaimProjectContext(
		context.Background(), parseUUID(projectID), parseUUID(testWorkspaceID))
	if err != nil {
		t.Fatalf("resolve claim project context: %v", err)
	}
	if _, ok := projectCtx.JenkinsEnv["JENKINS_BUILD_PARAMS"]; ok {
		t.Fatalf("jenkins env = %+v; want no build params for a job that takes none", projectCtx.JenkinsEnv)
	}
}

// Once a day has handed out its last number, a claim fails rather than naming a
// build the job would write over an artifact an earlier build already owns.
func TestProjectJenkinsBinding_ClaimFailsWhenDailySequenceIsExhausted(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x37)

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins exhausted sequence")
	connectionID := createJenkinsConnectionForTest(t, "Exhausted sequence connection")
	params := []ProjectJenkinsBuildParam{{Name: "SEQ", Value: "{{daily_seq}}"}}
	if w := putProjectJenkinsBindingWithParams(t, testUserID, projectID, connectionID, projectJenkinsTestJob, params); w.Code != http.StatusOK {
		t.Fatalf("seed binding: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if _, err := testPool.Exec(context.Background(), `
		INSERT INTO project_jenkins_daily_sequence (project_id, workspace_id, build_date, last_seq)
		VALUES ($1, $2, CURRENT_DATE, $3)
		ON CONFLICT (project_id, build_date) DO UPDATE SET last_seq = EXCLUDED.last_seq
	`, projectID, testWorkspaceID, maxProjectJenkinsDailySequence); err != nil {
		t.Fatalf("seed the day's last number: %v", err)
	}

	if _, err := testHandler.resolveClaimProjectContext(
		context.Background(), parseUUID(projectID), parseUUID(testWorkspaceID)); err == nil {
		t.Fatal("expected the claim context to fail once the day handed out its last number")
	}
}

// The binding names a connection and a job, and nothing it reads or writes
// carries the connection's API token back out.
func TestProjectJenkinsBinding_PutReadDeleteAreAudited(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x31)

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins binding")
	connectionID := createJenkinsConnectionForTest(t, "Binding CRUD")

	w := putProjectJenkinsBinding(t, testUserID, projectID, connectionID, projectJenkinsTestJob)
	if w.Code != http.StatusOK {
		t.Fatalf("put: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), projectJenkinsTestToken) {
		t.Fatalf("put response must not echo the token: %s", w.Body.String())
	}
	var put ProjectJenkinsBindingResponse
	if err := json.Unmarshal(w.Body.Bytes(), &put); err != nil {
		t.Fatalf("decode put: %v", err)
	}
	if put.Binding == nil || put.Binding.ConnectionID != connectionID || put.Binding.Job != projectJenkinsTestJob {
		t.Fatalf("put binding = %+v; want connection %s and job %q", put.Binding, connectionID, projectJenkinsTestJob)
	}

	w = httptest.NewRecorder()
	testHandler.GetProjectJenkinsBinding(w, projectJenkinsRequest(
		testUserID, http.MethodGet, "/api/projects/"+projectID+"/jenkins", nil, "id", projectID))
	if w.Code != http.StatusOK {
		t.Fatalf("get: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), projectJenkinsTestToken) {
		t.Fatalf("get response must not carry the token: %s", w.Body.String())
	}
	var get ProjectJenkinsBindingResponse
	if err := json.Unmarshal(w.Body.Bytes(), &get); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if get.Binding == nil || get.Binding.ConnectionName != "Binding CRUD" {
		t.Fatalf("get binding = %+v; want the stored binding named after its connection", get.Binding)
	}

	// The audit row records who changed the build target, never the token.
	var details string
	if err := testPool.QueryRow(context.Background(), `
		SELECT details::text FROM activity_log
		WHERE workspace_id = $1 AND action = $2 AND details->>'project_id' = $3
		ORDER BY created_at DESC LIMIT 1
	`, testWorkspaceID, projectJenkinsActivityUpdated, projectID).Scan(&details); err != nil {
		t.Fatalf("read audit details: %v", err)
	}
	if strings.Contains(details, projectJenkinsTestToken) {
		t.Errorf("audit details must not contain the token, got: %s", details)
	}

	w = httptest.NewRecorder()
	testHandler.DeleteProjectJenkinsBinding(w, projectJenkinsRequest(
		testUserID, http.MethodDelete, "/api/projects/"+projectID+"/jenkins", nil, "id", projectID))
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d: %s", w.Code, w.Body.String())
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM project_jenkins_binding WHERE project_id = $1`, projectID); n != 0 {
		t.Fatalf("binding still stored after delete: %d rows", n)
	}

	// A second delete has nothing to remove and must say so rather than
	// writing an audit row for a binding that was never there.
	w = httptest.NewRecorder()
	testHandler.DeleteProjectJenkinsBinding(w, projectJenkinsRequest(
		testUserID, http.MethodDelete, "/api/projects/"+projectID+"/jenkins", nil, "id", projectID))
	if w.Code != http.StatusNotFound {
		t.Fatalf("second delete: expected 404, got %d: %s", w.Code, w.Body.String())
	}
	if n := dbfx.Count(t, `
		SELECT count(*) FROM activity_log
		WHERE workspace_id = $1 AND action = $2 AND details->>'project_id' = $3
	`, testWorkspaceID, projectJenkinsActivityDeleted, projectID); n != 1 {
		t.Fatalf("%s rows = %d after a delete that found nothing; want 1", projectJenkinsActivityDeleted, n)
	}

	// An unbound project reads as "builds nothing", not as an error.
	w = httptest.NewRecorder()
	testHandler.GetProjectJenkinsBinding(w, projectJenkinsRequest(
		testUserID, http.MethodGet, "/api/projects/"+projectID+"/jenkins", nil, "id", projectID))
	if w.Code != http.StatusOK {
		t.Fatalf("get after delete: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var unbound ProjectJenkinsBindingResponse
	if err := json.Unmarshal(w.Body.Bytes(), &unbound); err != nil {
		t.Fatalf("decode unbound get: %v", err)
	}
	if unbound.Binding != nil {
		t.Fatalf("binding = %+v; want null for a project that builds nothing", unbound.Binding)
	}
}

func TestProjectJenkinsBinding_RejectsInvalidWrites(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins validation")
	connectionID := createJenkinsConnectionForTest(t, "Validation connection")
	foreignConnectionID := createForeignJenkinsConnection(t, "foreign-project-jenkins-ws", "FPJ", "Foreign connection")

	cases := []struct {
		name         string
		connectionID string
		job          string
		want         int
	}{
		{"empty job", connectionID, "", http.StatusBadRequest},
		{"job with a leading slash", connectionID, "/build", http.StatusBadRequest},
		{"job with a control character", connectionID, "folder\nbuild", http.StatusBadRequest},
		{"connection id is not a uuid", "not-a-uuid", projectJenkinsTestJob, http.StatusBadRequest},
		// A binding that named another tenant's instance would have the claim
		// read that tenant's token.
		{"connection from another workspace", foreignConnectionID, projectJenkinsTestJob, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := putProjectJenkinsBinding(t, testUserID, projectID, tc.connectionID, tc.job)
			if w.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, w.Code, w.Body.String())
			}
			var stored int
			if err := testPool.QueryRow(ctx,
				`SELECT count(*) FROM project_jenkins_binding WHERE project_id = $1`, projectID).Scan(&stored); err != nil {
				t.Fatalf("count stored bindings: %v", err)
			}
			if stored != 0 {
				t.Fatalf("a rejected write stored %d bindings", stored)
			}
		})
	}
}

func TestProjectJenkinsBinding_PlainMemberForbidden(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins roles")
	connectionID := createJenkinsConnectionForTest(t, "Roles connection")
	if w := putProjectJenkinsBinding(t, testUserID, projectID, connectionID, projectJenkinsTestJob); w.Code != http.StatusOK {
		t.Fatalf("seed as owner: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	memberID := createPermissionTestMember(t, "pj-test-member@multica.test")

	cases := []struct {
		name   string
		method string
		body   any
		fn     func(http.ResponseWriter, *http.Request)
	}{
		{"get", http.MethodGet, nil, testHandler.GetProjectJenkinsBinding},
		{"put", http.MethodPut, map[string]any{"connection_id": connectionID, "job": "stolen"},
			testHandler.PutProjectJenkinsBinding},
		{"delete", http.MethodDelete, nil, testHandler.DeleteProjectJenkinsBinding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.fn(w, projectJenkinsRequest(memberID, tc.method,
				"/api/projects/"+projectID+"/jenkins", tc.body, "id", projectID))
			if w.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for a plain member, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

// An agent run must never read or change the build target every other run on
// this project starts with, not even when its backing human is an owner.
func TestProjectJenkinsBinding_AgentActorForbidden(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins actor")
	connectionID := createJenkinsConnectionForTest(t, "Actor connection")
	if w := putProjectJenkinsBinding(t, testUserID, projectID, connectionID, projectJenkinsTestJob); w.Code != http.StatusOK {
		t.Fatalf("seed as owner: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	hostAgentID := createHandlerTestAgent(t, "pj-actor-host-agent", nil)
	hostTaskID := createHandlerTestTaskForAgent(t, hostAgentID)

	cases := []struct {
		name   string
		method string
		body   any
		fn     func(http.ResponseWriter, *http.Request)
	}{
		{"get", http.MethodGet, nil, testHandler.GetProjectJenkinsBinding},
		{"put", http.MethodPut, map[string]any{"connection_id": connectionID, "job": "exfiltrated"},
			testHandler.PutProjectJenkinsBinding},
		{"delete", http.MethodDelete, nil, testHandler.DeleteProjectJenkinsBinding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := projectJenkinsRequest(testUserID, tc.method,
				"/api/projects/"+projectID+"/jenkins", tc.body, "id", projectID)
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

// A project id from another workspace must read as "no such project" rather
// than exposing that the project exists.
func TestProjectJenkinsBinding_ProjectInAnotherWorkspaceNotFound(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	_, foreignProjectID := foreignWorkspaceWithProject(t, "foreign-project-jenkins-binding-ws", "FPB")
	connectionID := createJenkinsConnectionForTest(t, "Foreign project connection")

	if w := putProjectJenkinsBinding(t, testUserID, foreignProjectID, connectionID, projectJenkinsTestJob); w.Code != http.StatusNotFound {
		t.Fatalf("write to a foreign project: expected 404, got %d: %s", w.Code, w.Body.String())
	}

	for _, tc := range []struct {
		name   string
		method string
		fn     func(http.ResponseWriter, *http.Request)
	}{
		{"get", http.MethodGet, testHandler.GetProjectJenkinsBinding},
		{"delete", http.MethodDelete, testHandler.DeleteProjectJenkinsBinding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.fn(w, projectJenkinsRequest(testUserID, tc.method,
				"/api/projects/"+foreignProjectID+"/jenkins", nil, "id", foreignProjectID))
			if w.Code != http.StatusNotFound {
				t.Fatalf("expected 404 for a foreign project, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

// The claim hands the agent the bound connection's settings, and they win over
// the agent's own custom_env: they are this project's build target, while the
// agent's env is shared by every project it runs on.
func TestProjectJenkinsBinding_ClaimLayersBindingEnvOverAgentEnv(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	enableAgentSecretsForTest(t, 0x32)

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins claim")
	connectionID := createJenkinsConnectionForTest(t, "Claim connection")
	if w := putProjectJenkinsBinding(t, testUserID, projectID, connectionID, projectJenkinsTestJob); w.Code != http.StatusOK {
		t.Fatalf("seed binding: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	agentEnv, err := json.Marshal(map[string]string{
		"JENKINS_URL": "https://jenkins.agent.example",
		"AGENT_ONLY":  "kept",
	})
	if err != nil {
		t.Fatal(err)
	}
	runtimeID := dbfx.Runtime(t, "project jenkins claim runtime")
	agentID := dbfx.Agent(t, "project jenkins claim agent", runtimeID, testutil.Cols{
		"custom_args": testutil.Raw("'[]'::jsonb"),
	})
	dbfx.Exec(t, `UPDATE agent SET custom_env = $1::jsonb WHERE id = $2`, agentEnv, agentID)
	issueID := dbfx.Issue(t, "issue in a project with a Jenkins binding", testutil.Cols{
		"project_id": projectID,
		"priority":   "medium",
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
	env := resp.Task.Agent.CustomEnv
	for key, want := range map[string]string{
		"JENKINS_URL":       projectJenkinsTestURL,
		"JENKINS_JOB":       projectJenkinsTestJob,
		"JENKINS_USER":      projectJenkinsTestUser,
		"JENKINS_API_TOKEN": projectJenkinsTestToken,
	} {
		if got := env[key]; got != want {
			t.Errorf("claim env %s = %q; want the bound connection's %q", key, got, want)
		}
	}
	if got := env["AGENT_ONLY"]; got != "kept" {
		t.Errorf("claim env AGENT_ONLY = %q; want the agent's own value preserved", got)
	}
}

// A project that binds no job adds nothing: the agent keeps whatever it runs
// with today, which is what lets a step read "nothing configured" and skip a
// build.
func TestProjectJenkinsBinding_ClaimWithoutBindingKeepsAgentEnv(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}

	projectID := createProjectJenkinsTestProject(t, "Project without a Jenkins binding")
	projectCtx, err := testHandler.resolveClaimProjectContext(
		context.Background(), parseUUID(projectID), parseUUID(testWorkspaceID))
	if err != nil {
		t.Fatalf("resolve claim project context: %v", err)
	}
	if len(projectCtx.JenkinsEnv) != 0 {
		t.Fatalf("jenkins env = %+v; want none", projectCtx.JenkinsEnv)
	}

	resp := AgentTaskResponse{Agent: &TaskAgentData{CustomEnv: map[string]string{"AGENT_ONLY": "kept"}}}
	projectCtx.applyTo(&resp)
	if len(resp.Agent.CustomEnv) != 1 || resp.Agent.CustomEnv["AGENT_ONLY"] != "kept" {
		t.Fatalf("agent env = %+v; want it untouched", resp.Agent.CustomEnv)
	}
}

// A connection token this replica cannot open must fail the claim context
// rather than degrade into "nothing configured": the step would then skip a
// build the project asked for.
func TestProjectJenkinsBinding_ClaimFailsClosedOnUnreadableToken(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}

	projectID := createProjectJenkinsTestProject(t, "Project Jenkins wrong key")

	enableAgentSecretsForTest(t, 0x33)
	connectionID := createJenkinsConnectionForTest(t, "Sealed token connection")
	if w := putProjectJenkinsBinding(t, testUserID, projectID, connectionID, projectJenkinsTestJob); w.Code != http.StatusOK {
		t.Fatalf("seed binding: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	enableAgentSecretsForTest(t, 0x34)
	if _, err := testHandler.resolveClaimProjectContext(
		context.Background(), parseUUID(projectID), parseUUID(testWorkspaceID)); err == nil {
		t.Fatal("expected the claim context to fail when the connection token cannot be opened")
	}
}

// Deleting a workspace must take its projects' build targets and the
// connections they name with it: a surviving row would still be injected into a
// run if the ids were ever reused.
func TestDeleteWorkspace_PurgesProjectJenkinsBindings(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	const slug = "handler-tests-delete-project-jenkins"
	_, _ = testPool.Exec(ctx, `DELETE FROM workspace WHERE slug = $1`, slug)
	var wsID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO workspace (name, slug, description) VALUES ('Project Jenkins Teardown', $1, '') RETURNING id
	`, slug).Scan(&wsID); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM project_jenkins_daily_sequence WHERE workspace_id = $1`, wsID)
		testPool.Exec(context.Background(), `DELETE FROM project_jenkins_binding WHERE workspace_id = $1`, wsID)
		testPool.Exec(context.Background(), `DELETE FROM workspace_jenkins_connection WHERE workspace_id = $1`, wsID)
		testPool.Exec(context.Background(), `DELETE FROM workspace WHERE id = $1`, wsID)
	})
	if _, err := testPool.Exec(ctx,
		`INSERT INTO member (workspace_id, user_id, role) VALUES ($1, $2, 'owner')`, wsID, testUserID); err != nil {
		t.Fatalf("create owner member: %v", err)
	}

	projectID := dbfx.Project(t, "Teardown project", testutil.Cols{"workspace_id": wsID})
	connectionID := createJenkinsConnectionInWorkspace(t, wsID, "Teardown connection",
		projectJenkinsTestURL, projectJenkinsTestUser, projectJenkinsTestToken)
	if _, err := testPool.Exec(ctx, `
		INSERT INTO project_jenkins_binding (project_id, workspace_id, connection_id, job)
		VALUES ($1, $2, $3, $4)
	`, projectID, wsID, connectionID, projectJenkinsTestJob); err != nil {
		t.Fatalf("seed project jenkins binding: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO project_jenkins_daily_sequence (project_id, workspace_id, build_date, last_seq)
		VALUES ($1, $2, CURRENT_DATE, 1)
	`, projectID, wsID); err != nil {
		t.Fatalf("seed project jenkins daily sequence: %v", err)
	}

	w := httptest.NewRecorder()
	testHandler.DeleteWorkspace(w, withURLParam(
		newRequest(http.MethodDelete, "/api/workspaces/"+wsID, nil), "id", wsID))
	if w.Code != http.StatusNoContent {
		t.Fatalf("DeleteWorkspace: expected 204, got %d: %s", w.Code, w.Body.String())
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM project_jenkins_binding WHERE workspace_id = $1`, wsID); n != 0 {
		t.Fatalf("workspace teardown left %d project Jenkins bindings", n)
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM project_jenkins_daily_sequence WHERE workspace_id = $1`, wsID); n != 0 {
		t.Fatalf("workspace teardown left %d project Jenkins daily sequences", n)
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM workspace_jenkins_connection WHERE workspace_id = $1`, wsID); n != 0 {
		t.Fatalf("workspace teardown left %d Jenkins connections", n)
	}
}
