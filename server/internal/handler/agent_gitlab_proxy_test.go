package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/repoid"
	"github.com/multica-ai/multica/server/internal/testutil"
)

// agentGitLabProxyFixture is a workspace whose only repository lives on a fake
// GitLab, with a token stored for it, plus the agent a run would act as.
type agentGitLabProxyFixture struct {
	workspaceID string
	agentID     string
	identity    string
	token       string
}

func newAgentGitLabProxyFixture(t *testing.T, slug string, repoURLs ...string) agentGitLabProxyFixture {
	t.Helper()

	repos := make([]map[string]string, 0, len(repoURLs))
	for _, repoURL := range repoURLs {
		repos = append(repos, map[string]string{"url": repoURL})
	}
	encoded, err := json.Marshal(repos)
	if err != nil {
		t.Fatalf("encode repos: %v", err)
	}

	workspaceID := dbfx.Workspace(t, "GitLab Proxy", slug, testutil.Cols{"repos": string(encoded)})
	agentID := dbfx.Agent(t, "GitLab Proxy Agent", "", testutil.Cols{"workspace_id": workspaceID})

	const token = "glpat-proxy-test-token"
	for _, repoURL := range repoURLs {
		identity := repoid.Identity(repoURL)
		if identity == "" {
			t.Fatalf("fixture repository %q has no identity", repoURL)
		}
		dbfx.InsertNoID(t, "workspace_repo_credential", testutil.Cols{
			"workspace_id":  workspaceID,
			"repo_identity": identity,
			"value":         token,
		}, "workspace_id = $1 AND repo_identity = $2", workspaceID, identity)
	}

	fixture := agentGitLabProxyFixture{workspaceID: workspaceID, agentID: agentID, token: token}
	if len(repoURLs) > 0 {
		fixture.identity = repoid.Identity(repoURLs[0])
	}
	return fixture
}

// call sends one proxy request the way the auth middleware stamps an agent run.
func (f agentGitLabProxyFixture) call(t *testing.T, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, agentGitLabProxyPrefix+target, reader)
	req.Header.Set("X-Actor-Source", "task_token")
	req.Header.Set("X-Workspace-ID", f.workspaceID)
	req.Header.Set("X-Agent-ID", f.agentID)
	req.Header.Set("X-Task-ID", "6f1b9f2e-0f2a-4a1e-9a6f-3f0a5d1c7b11")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	testHandler.AgentGitLabProxy(rec, req)
	return rec
}

func (f agentGitLabProxyFixture) auditRows(t *testing.T) int {
	t.Helper()
	return dbfx.Count(t,
		`SELECT count(*) FROM activity_log WHERE workspace_id = $1 AND action = $2`,
		f.workspaceID, agentGitLabActivityAction)
}

func TestParseAgentGitLabPath(t *testing.T) {
	cases := []struct {
		name        string
		path        string
		wantProject string
		wantRest    string
		wantErr     bool
	}{
		{
			name:        "namespaced project stays one encoded segment",
			path:        agentGitLabProxyPrefix + "/api/v4/projects/chengdu%2Fportal2.0/merge_requests",
			wantProject: "chengdu%2Fportal2.0",
			wantRest:    "/merge_requests",
		},
		{
			name:        "unencoded project path parses and is refused by the allowlist",
			path:        agentGitLabProxyPrefix + "/api/v4/projects/chengdu/portal2.0/merge_requests",
			wantProject: "chengdu",
			wantRest:    "/portal2.0/merge_requests",
		},
		{
			name:        "encoded branch slash is kept for the branch endpoint",
			path:        agentGitLabProxyPrefix + "/api/v4/projects/chengdu%2Fportal2.0/repository/branches/feature%2Fone",
			wantProject: "chengdu%2Fportal2.0",
			wantRest:    "/repository/branches/feature%2Fone",
		},
		{name: "no proxy prefix", path: "/api/v4/projects/a/merge_requests", wantErr: true},
		{name: "no gitlab api prefix", path: agentGitLabProxyPrefix + "/api/v3/projects/a/merge_requests", wantErr: true},
		{name: "project without an endpoint", path: agentGitLabProxyPrefix + "/api/v4/projects/a", wantErr: true},
		{name: "empty project", path: agentGitLabProxyPrefix + "/api/v4/projects//merge_requests", wantErr: true},
		{name: "raw slash inside the project segment", path: agentGitLabProxyPrefix + "/api/v4/projects/a/b/merge_requests", wantErr: false,
			wantProject: "a", wantRest: "/b/merge_requests"},
		{
			name:    "encoded traversal",
			path:    agentGitLabProxyPrefix + "/api/v4/projects/a/repository/branches/..%2F..%2Fadmin",
			wantErr: true,
		},
		{name: "plain traversal", path: agentGitLabProxyPrefix + "/api/v4/projects/a/repository/branches/../admin", wantErr: true},
		{name: "invalid percent encoding", path: agentGitLabProxyPrefix + "/api/v4/projects/a/repository/branches/%zz", wantErr: true},
		{name: "space in the path", path: agentGitLabProxyPrefix + "/api/v4/projects/a/repository/branches/a b", wantErr: true},
		{name: "query character in the path", path: agentGitLabProxyPrefix + "/api/v4/projects/a/merge_requests?x=1", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project, rest, err := parseAgentGitLabPath(tc.path)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseAgentGitLabPath(%q) = (%q, %q, nil), want an error", tc.path, project, rest)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAgentGitLabPath(%q): %v", tc.path, err)
			}
			if project != tc.wantProject || rest != tc.wantRest {
				t.Fatalf("parseAgentGitLabPath(%q) = (%q, %q), want (%q, %q)",
					tc.path, project, rest, tc.wantProject, tc.wantRest)
			}
		})
	}
}

func TestAgentGitLabRouteAllowed(t *testing.T) {
	allowed := []struct {
		method string
		rest   string
	}{
		{http.MethodGet, "/merge_requests"},
		{http.MethodPost, "/merge_requests"},
		{http.MethodGet, "/merge_requests/12"},
		{http.MethodPut, "/merge_requests/12"},
		{http.MethodPut, "/merge_requests/12/merge"},
		{http.MethodPost, "/repository/commits"},
		{http.MethodGet, "/repository/compare"},
		{http.MethodGet, "/repository/branches/main"},
		{http.MethodGet, "/repository/branches/feature%2Fone"},
	}
	for _, tc := range allowed {
		if !agentGitLabRouteAllowed(tc.method, tc.rest) {
			t.Errorf("%s %s should be proxied", tc.method, tc.rest)
		}
	}

	refused := []struct {
		method string
		rest   string
	}{
		{http.MethodDelete, "/merge_requests/12"},
		{http.MethodPost, "/repository/branches/main"},
		{http.MethodGet, "/merge_requests/12/merge"},
		{http.MethodGet, "/merge_requests/abc"},
		{http.MethodGet, "/repository/branches"},
		{http.MethodGet, "/repository/branches/main/protect"},
		{http.MethodGet, "/repository/files/raw"},
		{http.MethodGet, "/"},
		{http.MethodGet, "/portal2.0/merge_requests"},
	}
	for _, tc := range refused {
		if agentGitLabRouteAllowed(tc.method, tc.rest) {
			t.Errorf("%s %s should not be proxied", tc.method, tc.rest)
		}
	}

	if !agentGitLabPathProxied("/merge_requests/12") {
		t.Error("a proxied path should be reported as known regardless of method")
	}
	if agentGitLabPathProxied("/repository/files/raw") {
		t.Error("an unproxied path should not be reported as known")
	}
}

func TestResolveAgentGitLabUpstream(t *testing.T) {
	tokens := map[string]string{
		"gitlab.internal/chengdu/portal2.0":     "portal-token",
		"gitlab.internal/hd/second-classroom":   "classroom-token",
		"github.com/mario306623/multica":        "github-token",
		"gitlab.internal/chengdu/no-credential": "",
		"gitlab.internal/chengdu/ssh-only":      "ssh-token",
		"gitlab.internal/chengdu/local-path":    "local-token",
	}
	repos := []RepoData{
		{URL: "https://gitlab.internal/chengdu/portal2.0.git"},
		{URL: "https://gitlab.internal/hd/second-classroom"},
		{URL: "https://github.com/Mario306623/multica"},
		{URL: "https://gitlab.internal/chengdu/no-credential"},
		{URL: "git@gitlab.internal:chengdu/ssh-only.git"},
		{URL: "/srv/git/local-path"},
	}

	upstream, err := resolveAgentGitLabUpstream(repos, tokens, "chengdu/portal2.0")
	if err != nil {
		t.Fatalf("resolve chengdu/portal2.0: %v", err)
	}
	if upstream.Origin != "https://gitlab.internal" || upstream.Token != "portal-token" {
		t.Fatalf("resolved %+v, want the portal2.0 origin and token", upstream)
	}
	if upstream.Identity != "gitlab.internal/chengdu/portal2.0" {
		t.Fatalf("identity = %q, want the repository identity", upstream.Identity)
	}

	// The same repository listed twice — a workspace repo and a project
	// resource — is one repository, not an ambiguity.
	duplicated := append(append([]RepoData{}, repos...), RepoData{URL: "git@gitlab.internal:chengdu/portal2.0.git"})
	if _, err := resolveAgentGitLabUpstream(duplicated, tokens, "chengdu/portal2.0"); err != nil {
		t.Fatalf("duplicate spelling of one repository: %v", err)
	}

	if _, err := resolveAgentGitLabUpstream(repos, tokens, "chengdu/unknown"); err == nil {
		t.Error("a project the workspace does not keep should not resolve")
	}
	if _, err := resolveAgentGitLabUpstream(repos, tokens, "chengdu/no-credential"); err == nil {
		t.Error("a repository without a stored token should not resolve")
	}
	if _, err := resolveAgentGitLabUpstream(repos, tokens, "chengdu/ssh-only"); err == nil {
		t.Error("an SSH repository has no REST API to call and should not resolve")
	}
	if _, err := resolveAgentGitLabUpstream(repos, tokens, "chengdu/local-path"); err == nil {
		t.Error("a local-path repository should not resolve")
	}

	// The same project path on two instances is ambiguous: guessing would send
	// one instance's token to the other.
	ambiguousTokens := map[string]string{
		"gitlab-a.internal/chengdu/portal2.0": "a-token",
		"gitlab-b.internal/chengdu/portal2.0": "b-token",
	}
	ambiguous := []RepoData{
		{URL: "https://gitlab-a.internal/chengdu/portal2.0"},
		{URL: "https://gitlab-b.internal/chengdu/portal2.0"},
	}
	if _, err := resolveAgentGitLabUpstream(ambiguous, ambiguousTokens, "chengdu/portal2.0"); err == nil {
		t.Error("two instances serving the same project path should be refused as ambiguous")
	}
}

func TestAgentGitLabProxyForwardsWithRepositoryToken(t *testing.T) {
	type upstreamCall struct {
		method        string
		path          string
		query         string
		token         string
		authorization string
		body          string
		contentType   string
	}
	var got upstreamCall
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = upstreamCall{
			method:        r.Method,
			path:          r.URL.EscapedPath(),
			query:         r.URL.RawQuery,
			token:         r.Header.Get("PRIVATE-TOKEN"),
			authorization: r.Header.Get("Authorization"),
			body:          string(body),
			contentType:   r.Header.Get("Content-Type"),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"iid":7,"web_url":"https://gitlab.internal/chengdu/portal2.0/-/merge_requests/7"}`))
	}))
	defer upstream.Close()

	fixture := newAgentGitLabProxyFixture(t, "agent-gitlab-forward", upstream.URL+"/chengdu/portal2.0")

	rec := fixture.call(t, http.MethodPost, "/api/v4/projects/chengdu%2Fportal2.0/merge_requests",
		`{"source_branch":"work","target_branch":"main"}`,
		map[string]string{
			"Content-Type":  "application/json",
			"Authorization": "Bearer mat_caller-token",
			"PRIVATE-TOKEN": "caller-supplied-token",
		})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"iid":7`) {
		t.Fatalf("body = %s, want the upstream response", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), fixture.token) {
		t.Fatal("the repository token must never reach the caller")
	}
	if got.method != http.MethodPost {
		t.Errorf("upstream method = %q, want POST", got.method)
	}
	if got.path != "/api/v4/projects/chengdu%2Fportal2.0/merge_requests" {
		t.Errorf("upstream path = %q, want the encoded project path", got.path)
	}
	if got.query != "" {
		t.Errorf("upstream query = %q, want none", got.query)
	}
	if got.token != fixture.token {
		t.Errorf("upstream PRIVATE-TOKEN = %q, want the stored repository token", got.token)
	}
	if got.authorization != "" {
		t.Errorf("the caller's Authorization header reached upstream: %q", got.authorization)
	}
	if got.body != `{"source_branch":"work","target_branch":"main"}` {
		t.Errorf("upstream body = %q, want the request body", got.body)
	}
	if got.contentType != "application/json" {
		t.Errorf("upstream Content-Type = %q, want the caller's", got.contentType)
	}

	if rows := fixture.auditRows(t); rows != 1 {
		t.Fatalf("activity rows = %d, want exactly one recorded call", rows)
	}
	var details string
	dbfx.QueryRow(t,
		`SELECT details::text FROM activity_log WHERE workspace_id = $1 AND action = $2`,
		fixture.workspaceID, agentGitLabActivityAction).Scan(&details)
	for _, want := range []string{fixture.identity, "POST", "chengdu/portal2.0/merge_requests", fixture.agentID} {
		if !strings.Contains(details, want) {
			t.Errorf("audit details %s do not mention %q", details, want)
		}
	}
	if strings.Contains(details, fixture.token) {
		t.Fatal("the audit row must not carry the token")
	}
}

func TestAgentGitLabProxyForwardsQueryString(t *testing.T) {
	gotQuery := ""
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte("[]"))
	}))
	defer upstream.Close()

	fixture := newAgentGitLabProxyFixture(t, "agent-gitlab-query", upstream.URL+"/chengdu/portal2.0")
	rec := fixture.call(t, http.MethodGet,
		"/api/v4/projects/chengdu%2Fportal2.0/merge_requests?state=opened&source_branch=work", "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	if gotQuery != "state=opened&source_branch=work" {
		t.Fatalf("upstream query = %q, want the caller's query string", gotQuery)
	}
}

func TestAgentGitLabProxyRefusesUnproxiedEndpoint(t *testing.T) {
	called := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	fixture := newAgentGitLabProxyFixture(t, "agent-gitlab-refused", upstream.URL+"/chengdu/portal2.0")

	cases := []struct {
		name       string
		method     string
		target     string
		wantStatus int
	}{
		{"unlisted endpoint", http.MethodGet, "/api/v4/projects/chengdu%2Fportal2.0/repository/files/raw", http.StatusForbidden},
		{"unlisted method on a proxied path", http.MethodDelete, "/api/v4/projects/chengdu%2Fportal2.0/merge_requests/7", http.StatusMethodNotAllowed},
		{"project the workspace does not keep", http.MethodGet, "/api/v4/projects/chengdu%2Fother/merge_requests", http.StatusNotFound},
		{"project path left unencoded", http.MethodGet, "/api/v4/projects/chengdu/portal2.0/merge_requests", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			rec := fixture.call(t, tc.method, tc.target, "", nil)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if called {
				t.Fatal("a refused call must not reach GitLab")
			}
		})
	}
	if rows := fixture.auditRows(t); rows != 0 {
		t.Fatalf("activity rows = %d, want none for refused calls", rows)
	}
}

func TestAgentGitLabProxyRefusesCallerWithoutTaskToken(t *testing.T) {
	called := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	fixture := newAgentGitLabProxyFixture(t, "agent-gitlab-human", upstream.URL+"/chengdu/portal2.0")

	req := httptest.NewRequest(http.MethodGet,
		agentGitLabProxyPrefix+"/api/v4/projects/chengdu%2Fportal2.0/merge_requests", nil)
	req.Header.Set("X-Workspace-ID", fixture.workspaceID)
	req.Header.Set("X-Agent-ID", fixture.agentID)
	rec := httptest.NewRecorder()
	testHandler.AgentGitLabProxy(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body %s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("a caller without a task token must not reach GitLab")
	}
	if rows := fixture.auditRows(t); rows != 0 {
		t.Fatalf("activity rows = %d, want none", rows)
	}
}
