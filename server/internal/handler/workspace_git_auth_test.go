package handler

import (
	"encoding/base64"
	"maps"
	"reflect"
	"strings"
	"testing"
)

// The derived git authentication has to stay invisible to everyone except the
// git process: it must never leak a token to a host the workspace merely keeps a
// repository on, it must never renumber or replace the git config entries an
// admin configured, and the fixed settings must reach every workspace.

const (
	gitAuthTestToken  = "glpat-test-token-0001"
	gitAuthTestOrigin = "https://10.0.26.27"
	gitAuthTestRepo   = "https://10.0.26.27/chengdu/portal2.0.git"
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

func TestDeriveGitLabGitAuthEnv(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(
		map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
		[]RepoData{{URL: gitAuthTestRepo}},
	)

	if got["GIT_CONFIG_COUNT"] != "1" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 1", got["GIT_CONFIG_COUNT"])
	}
	if want := "http." + gitAuthTestOrigin + "/.extraHeader"; got["GIT_CONFIG_KEY_0"] != want {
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

// The fixed settings reach a workspace that stores nothing at all, so they can
// never depend on someone remembering to configure them.
func TestDeriveGitLabGitAuthEnvInjectsFixedSettings(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(map[string]string{}, nil)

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
	}, nil)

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
	}, nil)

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

	cases := []struct {
		name  string
		env   map[string]string
		repos []RepoData
	}{
		{
			name:  "no token",
			env:   map[string]string{},
			repos: []RepoData{{URL: gitAuthTestRepo}},
		},
		{
			name: "no repositories",
			env:  map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
		},
		{
			name: "repository over ssh",
			env:  map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
			repos: []RepoData{
				{URL: "git@10.0.26.27:chengdu/portal2.0.git"},
			},
		},
		{
			name: "repositories on two hosts",
			env:  map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
			repos: []RepoData{
				{URL: gitAuthTestRepo},
				{URL: "https://github.com/multica-ai/multica.git"},
			},
		},
		{
			name: "repositories on two schemes",
			env:  map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
			repos: []RepoData{
				{URL: gitAuthTestRepo},
				{URL: "http://10.0.26.27/chengdu/portal2.0.git"},
			},
		},
		{
			name: "repositories on two ports",
			env:  map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
			repos: []RepoData{
				{URL: gitAuthTestRepo},
				{URL: "https://10.0.26.27:8443/chengdu/portal2.0.git"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := deriveGitLabGitAuthEnv(tc.env, tc.repos)

			for name := range got {
				if strings.HasPrefix(strings.ToUpper(name), "GIT_CONFIG_") {
					t.Fatalf("env gained %s = %q, want no derived git config entry", name, got[name])
				}
			}
			if _, ok := got[gitLabAPIURLEnvKey]; ok {
				t.Fatalf("%s was derived without a single origin", gitLabAPIURLEnvKey)
			}
			for key, want := range fixedGitEnv {
				if got[key] != want {
					t.Fatalf("%s = %q, want the fixed %q", key, got[key], want)
				}
			}
		})
	}
}

// A header an admin configured is never replaced, and the instance URL is still
// derived so an agent can call the API without a second stored credential.
func TestDeriveGitLabGitAuthEnvKeepsConfiguredHeader(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(map[string]string{
		gitLabTokenCredentialKey: gitAuthTestToken,
		"GIT_CONFIG_COUNT":       "1",
		"GIT_CONFIG_KEY_0":       "http." + gitAuthTestOrigin + "/.extraHeader",
		"GIT_CONFIG_VALUE_0":     "Authorization: Basic configured-by-admin",
	}, []RepoData{{URL: gitAuthTestRepo}})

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
	got := deriveGitLabGitAuthEnv(map[string]string{
		gitLabTokenCredentialKey: gitAuthTestToken,
		gitLabAPIURLEnvKey:       configured,
	}, []RepoData{{URL: gitAuthTestRepo}})

	if got[gitLabAPIURLEnvKey] != configured {
		t.Fatalf("%s = %q, want the configured %q", gitLabAPIURLEnvKey, got[gitLabAPIURLEnvKey], configured)
	}
	if want := "http." + gitAuthTestOrigin + "/.extraHeader"; got["GIT_CONFIG_KEY_0"] != want {
		t.Fatalf("GIT_CONFIG_KEY_0 = %q, want the repository origin %q", got["GIT_CONFIG_KEY_0"], want)
	}
}

func TestDeriveGitLabGitAuthEnvKeepsConfiguredEntries(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		gitLabTokenCredentialKey: gitAuthTestToken,
		"GIT_CONFIG_COUNT":       "1",
		"GIT_CONFIG_KEY_0":       "url.https://example.com/.insteadOf",
		"GIT_CONFIG_VALUE_0":     "ex:",
	}
	got := deriveGitLabGitAuthEnv(env, []RepoData{{URL: gitAuthTestRepo}})

	if got["GIT_CONFIG_KEY_0"] != "url.https://example.com/.insteadOf" || got["GIT_CONFIG_VALUE_0"] != "ex:" {
		t.Fatalf("configured entry was rewritten: %v", got)
	}
	if got["GIT_CONFIG_COUNT"] != "2" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 2", got["GIT_CONFIG_COUNT"])
	}
	if want := "http." + gitAuthTestOrigin + "/.extraHeader"; got["GIT_CONFIG_KEY_1"] != want {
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

			env := maps.Clone(tc.env)
			env[gitLabTokenCredentialKey] = gitAuthTestToken

			got := deriveGitLabGitAuthEnv(env, []RepoData{{URL: gitAuthTestRepo}})

			if want := "http." + gitAuthTestOrigin + "/.extraHeader"; got["GIT_CONFIG_KEY_"+tc.wantIndex] != want {
				t.Fatalf("GIT_CONFIG_KEY_%s = %q, want %q", tc.wantIndex, got["GIT_CONFIG_KEY_"+tc.wantIndex], want)
			}
			if got["GIT_CONFIG_COUNT"] != tc.wantCount {
				t.Fatalf("GIT_CONFIG_COUNT = %q, want %q", got["GIT_CONFIG_COUNT"], tc.wantCount)
			}
		})
	}
}

func TestDeriveGitLabGitAuthEnvDerivesOneEntryForOneOrigin(t *testing.T) {
	t.Parallel()

	got := deriveGitLabGitAuthEnv(
		map[string]string{gitLabTokenCredentialKey: gitAuthTestToken},
		[]RepoData{
			{URL: gitAuthTestRepo},
			{URL: "https://10.0.26.27/chengdu/other.git"},
			{URL: "git@10.0.26.27:chengdu/portal2.0.git"},
		},
	)

	if got["GIT_CONFIG_COUNT"] != "1" {
		t.Fatalf("GIT_CONFIG_COUNT = %q, want 1: one origin, one entry", got["GIT_CONFIG_COUNT"])
	}
}

func TestDeriveGitLabGitAuthEnvDoesNotMutateInput(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		gitLabTokenCredentialKey: gitAuthTestToken,
		"GIT_SSL_NO_VERIFY":      "false",
	}
	before := maps.Clone(env)

	deriveGitLabGitAuthEnv(env, []RepoData{{URL: gitAuthTestRepo}})

	if !reflect.DeepEqual(env, before) {
		t.Fatalf("input env was mutated: %v, want %v", env, before)
	}
}
