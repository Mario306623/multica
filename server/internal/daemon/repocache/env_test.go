package repocache

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// The workspace credentials reach git through the context, so what matters
// here is that an override wins over the daemon's own environment, that the
// daemon-owned entries stay untouchable, and that a context without
// credentials builds exactly the environment the daemon used before.

const (
	credentialProbeKey = "MULTICA_REPOCACHE_CREDENTIAL_PROBE"
	daemonOnlyKey      = "MULTICA_REPOCACHE_DAEMON_ONLY"
	credentialOnlyKey  = "MULTICA_REPOCACHE_CREDENTIAL_ONLY"
)

// envEntries returns every entry of env whose name is key, in order. A child
// process keeps the last occurrence of a duplicated name, which is what the
// daemon-owned entries rely on.
func envEntries(env []string, key string) []string {
	var out []string
	for _, entry := range env {
		if name, _, ok := strings.Cut(entry, "="); ok && name == key {
			out = append(out, entry)
		}
	}
	return out
}

func requireEnvEntry(t *testing.T, env []string, want string) {
	t.Helper()
	for _, entry := range env {
		if entry == want {
			return
		}
	}
	t.Fatalf("git environment has no %q entry", want)
}

func TestGitEnvWithOverridesReplaceDaemonEntries(t *testing.T) {
	// Not parallel: the daemon environment is process-wide.
	clearGitConfigEnv(t)
	t.Setenv(credentialProbeKey, "daemon-value")
	t.Setenv(daemonOnlyKey, "kept-value")

	env := gitEnvWith(map[string]string{
		credentialProbeKey: "credential-value",
		credentialOnlyKey:  "added-value",
	})

	// The credential replaces the daemon entry in place rather than adding a
	// second one that the child would have to disambiguate.
	if got := envEntries(env, credentialProbeKey); len(got) != 1 || got[0] != credentialProbeKey+"=credential-value" {
		t.Fatalf("%s entries = %q; want exactly one credential value", credentialProbeKey, got)
	}
	// A credential the daemon does not have is appended.
	if got := envEntries(env, credentialOnlyKey); len(got) != 1 || got[0] != credentialOnlyKey+"=added-value" {
		t.Fatalf("%s entries = %q; want the credential appended once", credentialOnlyKey, got)
	}
	// Everything else the daemon had survives untouched.
	if got := envEntries(env, daemonOnlyKey); len(got) != 1 || got[0] != daemonOnlyKey+"=kept-value" {
		t.Fatalf("%s entries = %q; want the daemon entry kept", daemonOnlyKey, got)
	}
}

func TestGitEnvWithOverridesCannotDisableDaemonEntries(t *testing.T) {
	clearGitConfigEnv(t)

	env := gitEnvWith(map[string]string{
		"GIT_TERMINAL_PROMPT": "1",
		"GCM_INTERACTIVE":     "always",
	})

	// These are appended last on purpose: a credential must not be able to
	// turn a background clone back into an interactive login prompt.
	if got := envEntries(env, "GIT_TERMINAL_PROMPT"); len(got) == 0 || got[len(got)-1] != "GIT_TERMINAL_PROMPT=0" {
		t.Fatalf("GIT_TERMINAL_PROMPT entries = %q; want the daemon value last", got)
	}
	if got := envEntries(env, "GCM_INTERACTIVE"); len(got) == 0 || got[len(got)-1] != "GCM_INTERACTIVE=never" {
		t.Fatalf("GCM_INTERACTIVE entries = %q; want the daemon value last", got)
	}
}

func TestGitEnvWithOverridesContinueTheDaemonGitConfigIndex(t *testing.T) {
	clearGitConfigEnv(t)
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_0", "url.https://example.com/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "ex:")
	t.Setenv("GIT_CONFIG_KEY_1", "http.extraHeader")
	t.Setenv("GIT_CONFIG_VALUE_1", "Authorization: Bearer tok")

	// A credential that says nothing about git config must not shift the
	// daemon's own entries; safe.directory takes the next free index.
	env := gitEnvWith(map[string]string{credentialOnlyKey: "added-value"})

	requireEnvEntry(t, env, "GIT_CONFIG_COUNT=3")
	requireEnvEntry(t, env, "GIT_CONFIG_KEY_2=safe.directory")
	requireEnvEntry(t, env, "GIT_CONFIG_VALUE_2=*")
	requireEnvEntry(t, env, "GIT_CONFIG_KEY_0=url.https://example.com/.insteadOf")
	requireEnvEntry(t, env, "GIT_CONFIG_KEY_1=http.extraHeader")
}

func TestGitEnvWithOverridesThatCarryGitConfig(t *testing.T) {
	clearGitConfigEnv(t)

	// A credential may ship its own env-scoped git config; the index has to
	// continue from the merged count, not restart at zero.
	env := gitEnvWith(map[string]string{
		"GIT_CONFIG_COUNT":   "1",
		"GIT_CONFIG_KEY_0":   "http.extraHeader",
		"GIT_CONFIG_VALUE_0": "Authorization: Bearer credential",
	})

	requireEnvEntry(t, env, "GIT_CONFIG_COUNT=2")
	requireEnvEntry(t, env, "GIT_CONFIG_KEY_1=safe.directory")
	requireEnvEntry(t, env, "GIT_CONFIG_VALUE_1=*")
	requireEnvEntry(t, env, "GIT_CONFIG_KEY_0=http.extraHeader")
	requireEnvEntry(t, env, "GIT_CONFIG_VALUE_0=Authorization: Bearer credential")
}

func TestGitEnvFromContextWithoutCredentials(t *testing.T) {
	clearGitConfigEnv(t)

	if env := gitEnvFrom(context.Background()); env != nil {
		t.Fatalf("a plain context carries credentials: %v", env)
	}
	if env := gitEnvFrom(nil); env != nil {
		t.Fatalf("a nil context carries credentials: %v", env)
	}
	if env := gitEnvFrom(WithGitEnv(context.Background(), nil)); env != nil {
		t.Fatalf("an empty credential map became %v; want nil", env)
	}
	if env := gitEnvFrom(WithGitEnv(context.Background(), map[string]string{})); env != nil {
		t.Fatalf("an empty credential map became %v; want nil", env)
	}

	// Nothing attached means the environment the daemon built before
	// credentials existed, byte for byte.
	if got, want := gitEnvWith(gitEnvFrom(context.Background())), gitEnvWith(nil); !reflect.DeepEqual(got, want) {
		t.Fatal("a context without credentials changed the git environment")
	}
}

func TestWithGitEnvCopiesTheCallersMap(t *testing.T) {
	credentials := map[string]string{credentialOnlyKey: "value"}
	ctx := WithGitEnv(context.Background(), credentials)

	// The daemon reuses its cache map; mutating it afterwards must not reach
	// a git command that was already given the context.
	credentials[credentialOnlyKey] = "mutated"
	credentials[credentialProbeKey] = "added"

	got := gitEnvFrom(ctx)
	if len(got) != 1 || got[credentialOnlyKey] != "value" {
		t.Fatalf("gitEnvFrom = %v; want the map as it was when attached", got)
	}
}

func TestNewGitCommandContextCarriesCredentials(t *testing.T) {
	clearGitConfigEnv(t)

	ctx := WithGitEnv(context.Background(), map[string]string{credentialOnlyKey: "credential-value"})
	cmd := newGitCommandContext(ctx, "version")
	if got := envEntries(cmd.Env, credentialOnlyKey); len(got) != 1 || got[0] != credentialOnlyKey+"=credential-value" {
		t.Fatalf("git command env = %q; want the workspace credential", got)
	}

	// The non-context path is what local-only helpers and tests use, and it
	// must keep running without any credential.
	plain := newGitCommandContext(context.Background(), "version")
	if got := envEntries(plain.Env, credentialOnlyKey); len(got) != 0 {
		t.Fatalf("a command without credentials inherited %q", got)
	}
}
