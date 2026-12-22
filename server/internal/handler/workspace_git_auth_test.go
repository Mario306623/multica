package handler

import (
	"encoding/base64"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/repoid"
)

// The derived git authentication has to stay invisible to everyone except the
// git process: it must never send a token to a repository nobody stored one for,
// it must never renumber or replace the git config entries an admin configured,
// and the fixed settings must reach every workspace.

const (
	gitAuthTestToken      = "glpat-test-token-0001"
	gitAuthTestOtherToken = "glpat-test-token-0002"
	gitAuthTestOrigin     = "https://10.0.26.27"
	gitAuthTestRepo       = "https://10.0.26.27/chengdu/portal2.0.git"
	gitAuthTestOtherRepo  = "https://10.0.26.27/chengdu/other.git"
)

func decodeBasicAuthHeader(t *testing.T, value string) (string, string) {
	t.Helper()
	const prefix = "Authorization: Basic "
	if !strings.HasPrefix(value, prefix) {
		t.Fatalf("value %q is not a Basic authorization header", value)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, prefix))
	if err != nil {
		t.Fatalf("decode header payload: %v", err)
	}
	user, secret, ok := strings.Cut(string(decoded), ":")
	if !ok {
		t.Fatalf("decoded header %q is not <user>:<secret>", decoded)
	}
	return user, secret
}

// gitAuthHeaderKey is the git config key one repository's credential is scoped
// to: the repository's own URL, not its origin.
func gitAuthHeaderKey(repoURL string) string {
	return "http." + strings.TrimRight(repoURL, "/") + "/.extraHeader"
}

// tokensForRepos stores one token per repository the way the per-repository
// credential table keys it.
func tokensForRepos(repos []RepoData, token string) map[string]string {
	out := make(map[string]string, len(repos))
	for _, repo := range repos {
		if identity := repoid.Identity(repo.URL); identity != "" {
			out[identity] = token
		}
	}
	return out
}

func TestDeriveGitLabGitAuthEnvScopesHeaderToRepository(t *testing.T) {
	t.Parallel()

	repos := []RepoData{{URL: gitAuthTestRepo}}
	got := deriveGitLabGitAuthEnv(map[string]string{}, repos, tokensForRepos(repos, gitAuthTestToken))

	if got["GIT_CONFIG_COUNT"] != "1" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 1", got["GIT_CONFIG_COUNT"])
	}
	if want := gitAuthHeaderKey(gitAuthTestRepo); got["GIT_CONFIG_KEY_0"] != want {
		t.Fatalf("GIT_CONFIG_KEY_0 = %q, want %q", got["GIT_CONFIG_KEY_0"], want)
	}
	user, secret := decodeBasicAuthHeader(t, got["GIT_CONFIG_VALUE_0"])
	if user != gitLabTokenUser || secret != gitAuthTestToken {
		t.Fatalf("derived credentials = %q:%q, want %q:%q", user, secret, gitLabTokenUser, gitAuthTestToken)
	}
	if got[gitLabAPIURLEnvKey] != gitAuthTestOrigin {
		t.Fatalf("%s = %q, want the repository origin %q", gitLabAPIURLEnvKey, got[gitLabAPIURLEnvKey], gitAuthTestOrigin)
	}
	for key, want := range fixedGitEnv {
		if got[key] != want {
			t.Fatalf("%s = %q, want the fixed %q", key, got[key], want)
		}
	}
}

// Two repositories on one instance authenticate with their own tokens. git
// resolves http.<url>.* by longest URL prefix, so a header scoped to each
// repository's own URL keeps them apart.
func TestDeriveGitLabGitAuthEnvKeepsRepositoriesApart(t *testing.T) {
	t.Parallel()

	repos := []RepoData{{URL: gitAuthTestRepo}, {URL: gitAuthTestOtherRepo}}
	got := deriveGitLabGitAuthEnv(map[string]string{}, repos, map[string]string{
		repoid.Identity(gitAuthTestRepo):      gitAuthTestToken,
		repoid.Identity(gitAuthTestOtherRepo): gitAuthTestOtherToken,
	})

	if got["GIT_CONFIG_COUNT"] != "2" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 2", got["GIT_CONFIG_COUNT"])
	}
	if want := gitAuthHeaderKey(gitAuthTestRepo); got["GIT_CONFIG_KEY_0"] != want {
		t.Fatalf("GIT_CONFIG_KEY_0 = %q, want %q", got["GIT_CONFIG_KEY_0"], want)
	}
	if _, secret := decodeBasicAuthHeader(t, got["GIT_CONFIG_VALUE_0"]); secret != gitAuthTestToken {
		t.Fatalf("derived secret for %s = %q, want %q", gitAuthTestRepo, secret, gitAuthTestToken)
	}
	if want := gitAuthHeaderKey(gitAuthTestOtherRepo); got["GIT_CONFIG_KEY_1"] != want {
		t.Fatalf("GIT_CONFIG_KEY_1 = %q, want %q", got["GIT_CONFIG_KEY_1"], want)
	}
	if _, secret := decodeBasicAuthHeader(t, got["GIT_CONFIG_VALUE_1"]); secret != gitAuthTestOtherToken {
		t.Fatalf("derived secret for %s = %q, want %q", gitAuthTestOtherRepo, secret, gitAuthTestOtherToken)
	}
}

// A repository nobody stored a token for stays unauthenticated rather than
// borrowing one from a sibling on the same instance.
func TestDeriveGitLabGitAuthEnvLeavesUncredentialedRepositoryAlone(t *testing.T) {
	t.Parallel()

	repos := []RepoData{{URL: gitAuthTestRepo}, {URL: gitAuthTestOtherRepo}}
	got := deriveGitLabGitAuthEnv(map[string]string{}, repos, tokensForRepos(repos[1:], gitAuthTestToken))

	if got["GIT_CONFIG_COUNT"] != "1" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 1", got["GIT_CONFIG_COUNT"])
	}
	if want := gitAuthHeaderKey(gitAuthTestOtherRepo); got["GIT_CONFIG_KEY_0"] != want {
		t.Fatalf("GIT_CONFIG_KEY_0 = %q, want %q", got["GIT_CONFIG_KEY_0"], want)
	}
	for name, value := range got {
		if !strings.HasPrefix(strings.ToUpper(name), "GIT_CONFIG_KEY_") {
			continue
		}
		if strings.Contains(value, "portal2.0") {
			t.Fatalf("%s = %q, want no entry for the repository without a token", name, value)
		}
	}
}

// A credential is keyed by the repository's identity, so an https spelling of a
// repository stored under its ssh spelling still authenticates — while the ssh
// remote itself gets no entry, because it carries no HTTP authentication.
func TestDeriveGitLabGitAuthEnvMatchesCredentialAcrossURLSpellings(t *testing.T) {
	t.Parallel()

	const sshRepo = "git@10.0.26.27:chengdu/portal2.0.git"
	const httpsRepo = "https://10.0.26.27/chengdu/portal2.0"
	repos := []RepoData{{URL: sshRepo}, {URL: httpsRepo}}
	got := deriveGitLabGitAuthEnv(map[string]string{}, repos, tokensForRepos(repos[:1], gitAuthTestToken))

	if got["GIT_CONFIG_COUNT"] != "1" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 1: only the http remote takes a header", got["GIT_CONFIG_COUNT"])
	}
	if want := gitAuthHeaderKey(httpsRepo); got["GIT_CONFIG_KEY_0"] != want {
		t.Fatalf("GIT_CONFIG_KEY_0 = %q, want %q", got["GIT_CONFIG_KEY_0"], want)
	}
	if _, secret := decodeBasicAuthHeader(t, got["GIT_CONFIG_VALUE_0"]); secret != gitAuthTestToken {
		t.Fatalf("derived secret = %q, want the stored token", secret)
	}
}

// A workspace-wide GITLAB_TOKEN authenticates nothing: the per-repository table
// is the only source, and a workspace still storing one is waiting for the
// migration.
func TestDeriveGitLabGitAuthEnvIgnoresWorkspaceToken(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(
		map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
		[]RepoData{{URL: gitAuthTestRepo}},
		nil,
	)

	for name := range got {
		if strings.HasPrefix(strings.ToUpper(name), "GIT_CONFIG_") {
			t.Fatalf("env gained %s = %q, want no derived git config entry", name, got[name])
		}
	}
}

// The fixed settings reach a workspace that stores nothing at all, so they can
// never depend on someone remembering to configure them.
func TestDeriveGitLabGitAuthEnvInjectsFixedSettings(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(map[string]string{}, nil, nil)

	if !reflect.DeepEqual(got, fixedGitEnv) {
		t.Fatalf("env = %v, want exactly the fixed settings %v", got, fixedGitEnv)
	}
}

// A stored credential of the same name no longer wins: these settings are fixed.
func TestDeriveGitLabGitAuthEnvOverridesStoredFixedSettings(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(map[string]string{
		"GITLAB_SSL_VERIFY":   "true",
		"GIT_SSL_NO_VERIFY":   "false",
		"GIT_TERMINAL_PROMPT": "1",
	}, nil, nil)

	for key, want := range fixedGitEnv {
		if got[key] != want {
			t.Fatalf("%s = %q, want the fixed %q", key, got[key], want)
		}
	}
}

// A stored spelling that differs only in case is replaced too, and leaves no
// second entry behind for a platform that folds environment names.
func TestDeriveGitLabGitAuthEnvOverridesStoredFixedSettingsUnderAnotherCase(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(map[string]string{
		"gitlab_ssl_verify":   "true",
		"git_ssl_no_verify":   "false",
		"git_terminal_prompt": "1",
	}, nil, nil)

	if want := len(fixedGitEnv); len(got) != want {
		t.Fatalf("env = %v, want only the %d fixed settings", got, want)
	}
	for key, want := range fixedGitEnv {
		if got[key] != want {
			t.Fatalf("%s = %q, want the fixed %q", key, got[key], want)
		}
	}
}

func TestDeriveGitLabGitAuthEnvSkipsHeader(t *testing.T) {
	t.Parallel()

	const sshRepo = "git@10.0.26.27:chengdu/portal2.0.git"
	cases := []struct {
		name   string
		repos  []RepoData
		tokens map[string]string
	}{
		{
			name:  "no token stored",
			repos: []RepoData{{URL: gitAuthTestRepo}},
		},
		{
			name:   "no repositories",
			tokens: tokensForRepos([]RepoData{{URL: gitAuthTestRepo}}, gitAuthTestToken),
		},
		{
			name:   "repository over ssh",
			repos:  []RepoData{{URL: sshRepo}},
			tokens: tokensForRepos([]RepoData{{URL: sshRepo}}, gitAuthTestToken),
		},
		{
			name:  "token stored for another repository",
			repos: []RepoData{{URL: gitAuthTestRepo}},
			tokens: map[string]string{
				repoid.Identity(gitAuthTestOtherRepo): gitAuthTestToken,
			},
		},
		{
			name:   "repository url that names nothing",
			repos:  []RepoData{{URL: "not a url"}},
			tokens: map[string]string{"": gitAuthTestToken},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := deriveGitLabGitAuthEnv(map[string]string{}, tc.repos, tc.tokens)

			for name := range got {
				if strings.HasPrefix(strings.ToUpper(name), "GIT_CONFIG_") {
					t.Fatalf("env gained %s = %q, want no derived git config entry", name, got[name])
				}
			}
			for key, want := range fixedGitEnv {
				if got[key] != want {
					t.Fatalf("%s = %q, want the fixed %q", key, got[key], want)
				}
			}
		})
	}
}

// GITLAB_API_URL names one instance, so a workspace whose repositories span
// several hosts gets no derived value — while each repository still gets its own
// header.
func TestDeriveGitLabGitAuthEnvDerivesInstanceURLOnlyForOneOrigin(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		repos []RepoData
	}{
		{
			name: "repositories on two hosts",
			repos: []RepoData{
				{URL: gitAuthTestRepo},
				{URL: "https://github.com/multica-ai/multica.git"},
			},
		},
		{
			name: "repositories on two schemes",
			repos: []RepoData{
				{URL: gitAuthTestRepo},
				{URL: "http://10.0.26.27/chengdu/portal2.0.git"},
			},
		},
		{
			name: "repositories on two ports",
			repos: []RepoData{
				{URL: gitAuthTestRepo},
				{URL: "https://10.0.26.27:8443/chengdu/portal2.0.git"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := deriveGitLabGitAuthEnv(map[string]string{}, tc.repos, tokensForRepos(tc.repos, gitAuthTestToken))

			if value, ok := got[gitLabAPIURLEnvKey]; ok {
				t.Fatalf("%s = %q, want none without a single origin", gitLabAPIURLEnvKey, value)
			}
			if got["GIT_CONFIG_COUNT"] != "2" {
				t.Fatalf("GIT_CONFIG_COUNT = %q, want one entry per repository", got["GIT_CONFIG_COUNT"])
			}
		})
	}
}

// A header an admin configured is never replaced, and the instance URL is still
// derived so an agent can call the API without a second stored credential.
func TestDeriveGitLabGitAuthEnvKeepsConfiguredHeader(t *testing.T) {
	t.Parallel()

	repos := []RepoData{{URL: gitAuthTestRepo}}
	got := deriveGitLabGitAuthEnv(map[string]string{
		"GIT_CONFIG_COUNT":   "1",
		"GIT_CONFIG_KEY_0":   gitAuthHeaderKey(gitAuthTestRepo),
		"GIT_CONFIG_VALUE_0": "Authorization: Basic configured-by-admin",
	}, repos, tokensForRepos(repos, gitAuthTestToken))

	if got["GIT_CONFIG_COUNT"] != "1" || got["GIT_CONFIG_KEY_1"] != "" {
		t.Fatalf("configured git config entries were renumbered: %v", got)
	}
	if got["GIT_CONFIG_VALUE_0"] != "Authorization: Basic configured-by-admin" {
		t.Fatalf("configured header was replaced: %q", got["GIT_CONFIG_VALUE_0"])
	}
	if got[gitLabAPIURLEnvKey] != gitAuthTestOrigin {
		t.Fatalf("%s = %q, want the repository origin %q", gitLabAPIURLEnvKey, got[gitLabAPIURLEnvKey], gitAuthTestOrigin)
	}
}

// An instance URL an admin stored is never overwritten by the derived origin.
func TestDeriveGitLabGitAuthEnvKeepsConfiguredInstanceURL(t *testing.T) {
	t.Parallel()

	const configured = "https://gitlab.example.com"
	repos := []RepoData{{URL: gitAuthTestRepo}}
	got := deriveGitLabGitAuthEnv(map[string]string{
		gitLabAPIURLEnvKey: configured,
	}, repos, tokensForRepos(repos, gitAuthTestToken))

	if got[gitLabAPIURLEnvKey] != configured {
		t.Fatalf("%s = %q, want the configured %q", gitLabAPIURLEnvKey, got[gitLabAPIURLEnvKey], configured)
	}
	if want := gitAuthHeaderKey(gitAuthTestRepo); got["GIT_CONFIG_KEY_0"] != want {
		t.Fatalf("GIT_CONFIG_KEY_0 = %q, want %q", got["GIT_CONFIG_KEY_0"], want)
	}
}

func TestDeriveGitLabGitAuthEnvKeepsConfiguredEntries(t *testing.T) {
	t.Parallel()

	repos := []RepoData{{URL: gitAuthTestRepo}}
	got := deriveGitLabGitAuthEnv(map[string]string{
		"GIT_CONFIG_COUNT":   "1",
		"GIT_CONFIG_KEY_0":   "url.https://example.com/.insteadOf",
		"GIT_CONFIG_VALUE_0": "ex:",
	}, repos, tokensForRepos(repos, gitAuthTestToken))

	if got["GIT_CONFIG_KEY_0"] != "url.https://example.com/.insteadOf" || got["GIT_CONFIG_VALUE_0"] != "ex:" {
		t.Fatalf("configured entry was rewritten: %v", got)
	}
	if got["GIT_CONFIG_COUNT"] != "2" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 2", got["GIT_CONFIG_COUNT"])
	}
	if want := gitAuthHeaderKey(gitAuthTestRepo); got["GIT_CONFIG_KEY_1"] != want {
		t.Fatalf("GIT_CONFIG_KEY_1 = %q, want %q", got["GIT_CONFIG_KEY_1"], want)
	}
	if _, secret := decodeBasicAuthHeader(t, got["GIT_CONFIG_VALUE_1"]); secret != gitAuthTestToken {
		t.Fatalf("derived secret = %q, want the stored token", secret)
	}
}

func TestDeriveGitLabGitAuthEnvUsesFreeIndex(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		env       map[string]string
		wantIndex string
		wantCount string
	}{
		{
			name: "count ahead of the entries present",
			env: map[string]string{
				"GIT_CONFIG_COUNT":   "4",
				"GIT_CONFIG_KEY_0":   "url.https://example.com/.insteadOf",
				"GIT_CONFIG_VALUE_0": "ex:",
			},
			wantIndex: "4",
			wantCount: "5",
		},
		{
			name: "entry the count does not cover",
			env: map[string]string{
				"GIT_CONFIG_KEY_2":   "url.https://example.com/.insteadOf",
				"GIT_CONFIG_VALUE_2": "ex:",
			},
			wantIndex: "3",
			wantCount: "4",
		},
		{
			name: "lower case entry name",
			env: map[string]string{
				"git_config_key_0":   "url.https://example.com/.insteadOf",
				"git_config_value_0": "ex:",
			},
			wantIndex: "1",
			wantCount: "2",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			repos := []RepoData{{URL: gitAuthTestRepo}}
			got := deriveGitLabGitAuthEnv(maps.Clone(tc.env), repos, tokensForRepos(repos, gitAuthTestToken))

			if want := gitAuthHeaderKey(gitAuthTestRepo); got["GIT_CONFIG_KEY_"+tc.wantIndex] != want {
				t.Fatalf("GIT_CONFIG_KEY_%s = %q, want %q", tc.wantIndex, got["GIT_CONFIG_KEY_"+tc.wantIndex], want)
			}
			if got["GIT_CONFIG_COUNT"] != tc.wantCount {
				t.Fatalf("GIT_CONFIG_COUNT = %q, want %q", got["GIT_CONFIG_COUNT"], tc.wantCount)
			}
		})
	}
}

// A repository listed twice — the workspace list and a project resource naming
// the same URL — gets one entry, and an ssh spelling of it gets none.
func TestDeriveGitLabGitAuthEnvDerivesOneEntryPerRepository(t *testing.T) {
	t.Parallel()

	repos := []RepoData{
		{URL: gitAuthTestRepo},
		{URL: gitAuthTestOtherRepo},
		{URL: gitAuthTestRepo},
		{URL: "git@10.0.26.27:chengdu/portal2.0.git"},
	}
	got := deriveGitLabGitAuthEnv(map[string]string{}, repos, tokensForRepos(repos, gitAuthTestToken))

	if got["GIT_CONFIG_COUNT"] != "2" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 2: one entry per distinct http repository", got["GIT_CONFIG_COUNT"])
	}
}

func TestDeriveGitLabGitAuthEnvDoesNotMutateInput(t *testing.T) {
	t.Parallel()

	repos := []RepoData{{URL: gitAuthTestRepo}}
	env := map[string]string{"GIT_SSL_NO_VERIFY": "false"}
	before := maps.Clone(env)
	tokens := tokensForRepos(repos, gitAuthTestToken)

	deriveGitLabGitAuthEnv(env, repos, tokens)

	if !reflect.DeepEqual(env, before) {
		t.Fatalf("input env was mutated: %v, want %v", env, before)
	}
	if !reflect.DeepEqual(tokens, tokensForRepos(repos, gitAuthTestToken)) {
		t.Fatalf("input tokens were mutated: %v", tokens)
	}
}
