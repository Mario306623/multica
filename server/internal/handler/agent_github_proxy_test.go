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

// agentGitHubProxyFixture is a workspace whose only repository lives on a fake
// GitHub-compatible host, with a token stored for it, plus the agent a run
// would act as.
type agentGitHubProxyFixture struct {
	workspaceID string
	agentID     string
	identity    string
	token       string
}

func newAgentGitHubProxyFixture(t *testing.T, slug string, repoURLs ...string) agentGitHubProxyFixture {
	t.Helper()

	repos := make([]map[string]string, 0, len(repoURLs))
	for _, repoURL := range repoURLs {
		repos = append(repos, map[string]string{"url": repoURL})
	}
	encoded, err := json.Marshal(repos)
	if err != nil {
		t.Fatalf("encode repos: %v", err)
	}

	workspaceID := dbfx.Workspace(t, "GitHub Proxy", slug, testutil.Cols{"repos": string(encoded)})
	agentID := dbfx.Agent(t, "GitHub Proxy Agent", "", testutil.Cols{"workspace_id": workspaceID})

	const token = "ghp-proxy-test-token"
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

	fixture := agentGitHubProxyFixture{workspaceID: workspaceID, agentID: agentID, token: token}
	if len(repoURLs) > 0 {
		fixture.identity = repoid.Identity(repoURLs[0])
	}
	return fixture
}

// call sends one proxy request the way the auth middleware stamps an agent run.
func (f agentGitHubProxyFixture) call(t *testing.T, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, agentGitHubProxyPrefix+target, reader)
	req.Header.Set("X-Actor-Source", "task_token")
	req.Header.Set("X-Workspace-ID", f.workspaceID)
	req.Header.Set("X-Agent-ID", f.agentID)
	req.Header.Set("X-Task-ID", "6f1b9f2e-0f2a-4a1e-9a6f-3f0a5d1c7b11")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	testHandler.AgentGitHubProxy(rec, req)
	return rec
}

func (f agentGitHubProxyFixture) auditRows(t *testing.T) int {
	t.Helper()
	return dbfx.Count(t,
		`SELECT count(*) FROM activity_log WHERE workspace_id = $1 AND action = $2`,
		f.workspaceID, agentGitHubActivityAction)
}

func TestParseAgentGitHubPath(t *testing.T) {
	cases := []struct {
		name      string
		path      string
		wantOwner string
		wantRepo  string
		wantRest  string
		wantErr   bool
	}{
		{
			name:      "plain pulls path",
			path:      agentGitHubProxyPrefix + "/repos/Mario306623/multica/pulls",
			wantOwner: "Mario306623", wantRepo: "multica", wantRest: "/pulls",
		},
		{
			name:      "encoded branch slash kept for the branch endpoint",
			path:      agentGitHubProxyPrefix + "/repos/a/b/branches/feature%2Fone",
			wantOwner: "a", wantRepo: "b", wantRest: "/branches/feature%2Fone",
		},
		{
			name:      "multi-segment ref stays intact",
			path:      agentGitHubProxyPrefix + "/repos/a/b/git/refs/heads/feature/one",
			wantOwner: "a", wantRepo: "b", wantRest: "/git/refs/heads/feature/one",
		},
		{
			name:      "repository without an endpoint parses to an empty rest",
			path:      agentGitHubProxyPrefix + "/repos/a/b",
			wantOwner: "a", wantRepo: "b", wantRest: "",
		},
		{name: "no proxy prefix", path: "/repos/a/b/pulls", wantErr: true},
		{name: "no repos segment", path: agentGitHubProxyPrefix + "/projects/a/b/pulls", wantErr: true},
		{name: "missing repository", path: agentGitHubProxyPrefix + "/repos/a", wantErr: true},
		{name: "empty owner", path: agentGitHubProxyPrefix + "/repos//b/pulls", wantErr: true},
		{
			name:    "encoded slash in the owner leaves one segment",
			path:    agentGitHubProxyPrefix + "/repos/Mario306623%2Fmultica/pulls",
			wantErr: true,
		},
		{
			name:    "encoded traversal in the ref",
			path:    agentGitHubProxyPrefix + "/repos/a/b/git/refs/heads/..%2F..%2Fadmin",
			wantErr: true,
		},
		{name: "raw traversal", path: agentGitHubProxyPrefix + "/repos/a/b/branches/../admin", wantErr: true},
		{name: "invalid percent encoding", path: agentGitHubProxyPrefix + "/repos/a/b/branches/%zz", wantErr: true},
		{name: "space in the path", path: agentGitHubProxyPrefix + "/repos/a/b/branches/a b", wantErr: true},
		{name: "query character in the path", path: agentGitHubProxyPrefix + "/repos/a/b/pulls?x=1", wantErr: true},
		{name: "trailing slash in the ref", path: agentGitHubProxyPrefix + "/repos/a/b/git/refs/heads/", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owner, repoName, rest, err := parseAgentGitHubPath(tc.path)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseAgentGitHubPath(%q) = (%q, %q, %q, nil), want an error", tc.path, owner, repoName, rest)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAgentGitHubPath(%q): %v", tc.path, err)
			}
			if owner != tc.wantOwner || repoName != tc.wantRepo || rest != tc.wantRest {
				t.Fatalf("parseAgentGitHubPath(%q) = (%q, %q, %q), want (%q, %q, %q)",
					tc.path, owner, repoName, rest, tc.wantOwner, tc.wantRepo, tc.wantRest)
			}
		})
	}
}

func TestAgentGitHubAPIBase(t *testing.T) {
	cases := []struct {
		origin string
		want   string
	}{
		{"https://github.com", "https://api.github.com"},
		{"https://www.github.com", "https://api.github.com"},
		{"http://github.com", "https://api.github.com"},
		{"https://api.github.com", "https://api.github.com"},
		{"https://ghes.internal", "https://ghes.internal/api/v3"},
		{"https://ghes.internal:8443", "https://ghes.internal:8443/api/v3"},
		{"https://gitlab.internal", "https://gitlab.internal/api/v3"},
	}
	for _, tc := range cases {
		if got := agentGitHubAPIBase(tc.origin); got != tc.want {
			t.Errorf("agentGitHubAPIBase(%q) = %q, want %q", tc.origin, got, tc.want)
		}
	}
}

func TestAgentGitHubRouteAllowed(t *testing.T) {
	allowed := []struct {
		method string
		rest   string
	}{
		{http.MethodGet, "/pulls"},
		{http.MethodPost, "/pulls"},
		{http.MethodGet, "/pulls/12"},
		{http.MethodPatch, "/pulls/12"},
		{http.MethodPut, "/pulls/12/merge"},
		{http.MethodGet, "/compare"},
		{http.MethodGet, "/branches/main"},
		{http.MethodGet, "/branches/feature%2Fone"},
		{http.MethodPatch, "/git/refs/heads/main"},
		{http.MethodPatch, "/git/refs/heads/feature/one"},
	}
	for _, tc := range allowed {
		if !agentGitHubRouteAllowed(tc.method, tc.rest) {
			t.Errorf("%s %s should be proxied", tc.method, tc.rest)
		}
	}

	refused := []struct {
		method string
		rest   string
	}{
		{http.MethodDelete, "/pulls/12"},
		{http.MethodPost, "/git/refs/heads/main"},
		{http.MethodGet, "/git/refs/heads/main"},
		{http.MethodPut, "/pulls/12"},
		{http.MethodGet, "/pulls/abc"},
		{http.MethodGet, "/branches"},
		{http.MethodGet, "/reviews"},
		{http.MethodGet, "/contents/README.md"},
		{http.MethodGet, "/"},
		{http.MethodGet, ""},
	}
	for _, tc := range refused {
		if agentGitHubRouteAllowed(tc.method, tc.rest) {
			t.Errorf("%s %s should not be proxied", tc.method, tc.rest)
		}
	}

	if !agentGitHubPathProxied("/pulls/12") {
		t.Error("a proxied path should be reported as known regardless of method")
	}
	if agentGitHubPathProxied("/reviews") {
		t.Error("an unproxied path should not be reported as known")
	}
}

func TestResolveAgentGitHubUpstream(t *testing.T) {
	tokens := map[string]string{
		"github.com/Mario306623/multica":    "github-token",
		"github.com/acme/other":             "other-token",
		"ghes.internal/team/portal":         "ghes-token",
		"gitlab.internal/chengdu/portal2.0": "portal-token",
		"github.com/team/no-credential":     "",
		"github.com/team/ssh-only":          "ssh-token",
		"github.com/team/local-path":        "local-token",
		"ghes-a.internal/team/duplicated":   "a-token",
		"ghes-b.internal/team/duplicated":   "b-token",
	}
	repos := []RepoData{
		{URL: "https://github.com/Mario306623/multica"},
		{URL: "https://github.com/acme/other.git"},
		{URL: "https://ghes.internal/team/portal"},
		{URL: "https://gitlab.internal/chengdu/portal2.0"},
		{URL: "https://github.com/team/no-credential"},
		{URL: "git@github.com:team/ssh-only.git"},
		{URL: "/srv/git/local-path"},
		{URL: "https://ghes-a.internal/team/duplicated"},
		{URL: "https://ghes-b.internal/team/duplicated"},
	}

	// GitHub treats owner/repo casing as the same repository, so the match is
	// case-folded while the resolved identity keeps the registered spelling.
	upstream, err := resolveAgentGitHubUpstream(repos, tokens, "mario306623/multica")
	if err != nil {
		t.Fatalf("resolve mario306623/multica: %v", err)
	}
	if upstream.Origin != "https://github.com" || upstream.Token != "github-token" {
		t.Fatalf("resolved %+v, want the github.com origin and token", upstream)
	}

	if _, err := resolveAgentGitHubUpstream(repos, tokens, "team/portal"); err != nil {
		t.Fatalf("a GHES repository should resolve: %v", err)
	}
	// The same repository listed twice — a workspace repo and a project
	// resource — is one repository, not an ambiguity.
	duplicated := append(append([]RepoData{}, repos...), RepoData{URL: "git@github.com:Mario306623/multica.git"})
	if _, err := resolveAgentGitHubUpstream(duplicated, tokens, "Mario306623/multica"); err != nil {
		t.Fatalf("duplicate spelling of one repository: %v", err)
	}

	// The proxy does not guess providers from hosts: GitLab and GitHub
	// instances can both live on arbitrary internal hosts, so the caller
	// picks the prefix that matches its repository.
	if _, err := resolveAgentGitHubUpstream(repos, tokens, "chengdu/portal2.0"); err != nil {
		t.Fatalf("resolution is host-agnostic: %v", err)
	}
	if _, err := resolveAgentGitHubUpstream(repos, tokens, "team/unknown"); err == nil {
		t.Error("a repository the workspace does not keep should not resolve")
	}
	if _, err := resolveAgentGitHubUpstream(repos, tokens, "team/no-credential"); err == nil {
		t.Error("a repository without a stored token should not resolve")
	}
	if _, err := resolveAgentGitHubUpstream(repos, tokens, "team/ssh-only"); err == nil {
		t.Error("an SSH repository has no REST API to call and should not resolve")
	}
	if _, err := resolveAgentGitHubUpstream(repos, tokens, "team/local-path"); err == nil {
		t.Error("a local-path repository should not resolve")
	}

	// The same repository path on two instances is ambiguous: guessing would
	// send one instance's token to the other.
	if _, err := resolveAgentGitHubUpstream(repos, tokens, "team/duplicated"); err == nil {
		t.Error("two instances serving the same repository path should be refused as ambiguous")
	}
}

func TestAgentGitHubProxyForwardsWithRepositoryToken(t *testing.T) {
	type upstreamCall struct {
		method        string
		path          string
		query         string
		authorization string
		privateToken  string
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
			authorization: r.Header.Get("Authorization"),
			privateToken:  r.Header.Get("PRIVATE-TOKEN"),
			body:          string(body),
			contentType:   r.Header.Get("Content-Type"),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"number":7,"url":"https://github.com/MarioX/multica/pull/7"}`))
	}))
	defer upstream.Close()

	fixture := newAgentGitHubProxyFixture(t, "agent-github-forward", upstream.URL+"/MarioX/multica")

	// The caller spells the repository differently from the registered URL;
	// GitHub treats the two spellings as one repository.
	rec := fixture.call(t, http.MethodPost, "/repos/mariox/MULTICA/pulls",
		`{"title":"feat","head":"develop","base":"main"}`,
		map[string]string{
			"Content-Type":  "application/json",
			"Authorization": "Bearer mat_caller-token",
			"PRIVATE-TOKEN": "caller-supplied-token",
		})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"number":7`) {
		t.Fatalf("body = %s, want the upstream response", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), fixture.token) {
		t.Fatal("the repository token must never reach the caller")
	}
	if got.method != http.MethodPost {
		t.Errorf("upstream method = %q, want POST", got.method)
	}
	if got.path != "/api/v3/repos/mariox/MULTICA/pulls" {
		// A non-github.com host is treated as GitHub Enterprise Server, whose
		// API is mounted under /api/v3 on the instance itself.
		t.Errorf("upstream path = %q, want the caller's path under /api/v3", got.path)
	}
	if got.query != "" {
		t.Errorf("upstream query = %q, want none", got.query)
	}
	if got.authorization != "Bearer "+fixture.token {
		t.Errorf("upstream Authorization = %q, want the stored repository token as a bearer", got.authorization)
	}
	if got.privateToken != "" {
		t.Errorf("the caller's PRIVATE-TOKEN header reached upstream: %q", got.privateToken)
	}
	if got.body != `{"title":"feat","head":"develop","base":"main"}` {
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
		fixture.workspaceID, agentGitHubActivityAction).Scan(&details)
	for _, want := range []string{fixture.identity, "POST", "/repos/mariox/MULTICA/pulls", fixture.agentID} {
		if !strings.Contains(details, want) {
			t.Errorf("audit details %s do not mention %q", details, want)
		}
	}
	if strings.Contains(details, fixture.token) {
		t.Fatal("the audit row must not carry the token")
	}
}

func TestAgentGitHubProxyForwardsQueryString(t *testing.T) {
	gotQuery := ""
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte("[]"))
	}))
	defer upstream.Close()

	fixture := newAgentGitHubProxyFixture(t, "agent-github-query", upstream.URL+"/MarioX/multica")
	rec := fixture.call(t, http.MethodGet,
		"/repos/MarioX/multica/pulls?state=open&head=MarioX%3Adevelop", "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	if gotQuery != "state=open&head=MarioX%3Adevelop" {
		t.Fatalf("upstream query = %q, want the caller's query string", gotQuery)
	}
}

func TestAgentGitHubProxyCompareRewritesRefs(t *testing.T) {
	gotPath := ""
	gotQuery := ""
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"compare_url":"x"}`))
	}))
	defer upstream.Close()

	fixture := newAgentGitHubProxyFixture(t, "agent-github-compare", upstream.URL+"/MarioX/multica")
	rec := fixture.call(t, http.MethodGet,
		"/repos/MarioX/multica/compare?from=main&to=feature%2Fdevelop&per_page=5", "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	if gotPath != "/api/v3/repos/MarioX/multica/compare/main...feature%2Fdevelop" {
		t.Fatalf("upstream path = %q, want the refs joined with three dots", gotPath)
	}
	if gotQuery != "per_page=5" {
		t.Fatalf("upstream query = %q, want only the leftover parameters", gotQuery)
	}
}

func TestAgentGitHubProxyCompareRequiresRefs(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("an incomplete compare request must not reach GitHub")
	}))
	defer upstream.Close()

	fixture := newAgentGitHubProxyFixture(t, "agent-github-compare-bad", upstream.URL+"/MarioX/multica")
	rec := fixture.call(t, http.MethodGet, "/repos/MarioX/multica/compare?from=main", "", nil)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body.String())
	}
	if rows := fixture.auditRows(t); rows != 0 {
		t.Fatalf("activity rows = %d, want none for refused calls", rows)
	}
}

func TestAgentGitHubProxyForwardsRefReset(t *testing.T) {
	gotMethod := ""
	gotPath := ""
	gotBody := ""
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.EscapedPath()
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	fixture := newAgentGitHubProxyFixture(t, "agent-github-ref-reset", upstream.URL+"/MarioX/multica")
	rec := fixture.call(t, http.MethodPatch, "/repos/MarioX/multica/git/refs/heads/develop",
		`{"sha":"385167a7f19633ba070d329175fee9b9669c0dcc","force":true}`,
		map[string]string{"Content-Type": "application/json"})

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body %s", rec.Code, rec.Body.String())
	}
	if gotMethod != http.MethodPatch || gotPath != "/api/v3/repos/MarioX/multica/git/refs/heads/develop" {
		t.Fatalf("upstream call = %s %s, want PATCH /api/v3/repos/MarioX/multica/git/refs/heads/develop", gotMethod, gotPath)
	}
	if !strings.Contains(gotBody, `"force":true`) {
		t.Fatalf("upstream body = %q, want the caller's force reset", gotBody)
	}
}

func TestAgentGitHubProxyRefusesUnproxiedEndpoint(t *testing.T) {
	called := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	fixture := newAgentGitHubProxyFixture(t, "agent-github-refused", upstream.URL+"/MarioX/multica")

	cases := []struct {
		name       string
		method     string
		target     string
		wantStatus int
	}{
		{"unlisted endpoint", http.MethodGet, "/repos/MarioX/multica/reviews", http.StatusForbidden},
		{"unlisted method on a proxied path", http.MethodDelete, "/repos/MarioX/multica/pulls/7", http.StatusMethodNotAllowed},
		{"read of a write-only ref path", http.MethodGet, "/repos/MarioX/multica/git/refs/heads/main", http.StatusMethodNotAllowed},
		{"repository the workspace does not keep", http.MethodGet, "/repos/other/multica/pulls", http.StatusNotFound},
		{"branch with an encoded traversal", http.MethodGet, "/repos/MarioX/multica/branches/..%2F..%2Fadmin", http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			rec := fixture.call(t, tc.method, tc.target, "", nil)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if called {
				t.Fatal("a refused call must not reach GitHub")
			}
		})
	}
	if rows := fixture.auditRows(t); rows != 0 {
		t.Fatalf("activity rows = %d, want none for refused calls", rows)
	}
}

func TestAgentGitHubProxyRefusesCallerWithoutTaskToken(t *testing.T) {
	called := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	fixture := newAgentGitHubProxyFixture(t, "agent-github-human", upstream.URL+"/MarioX/multica")

	req := httptest.NewRequest(http.MethodGet,
		agentGitHubProxyPrefix+"/repos/MarioX/multica/pulls", nil)
	req.Header.Set("X-Workspace-ID", fixture.workspaceID)
	req.Header.Set("X-Agent-ID", fixture.agentID)
	rec := httptest.NewRecorder()
	testHandler.AgentGitHubProxy(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body %s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("a caller without a task token must not reach GitHub")
	}
	if rows := fixture.auditRows(t); rows != 0 {
		t.Fatalf("activity rows = %d, want none", rows)
	}
}
