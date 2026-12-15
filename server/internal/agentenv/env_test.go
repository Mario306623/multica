package agentenv

import (
	"testing"

	"github.com/multica-ai/multica/server/internal/daemon/execenv"
)

// The reserved list is duplicated rather than imported so this package stays
// free of the daemon's dependencies. This test is what keeps the copy honest.
func TestReservedKeysMatchExecenv(t *testing.T) {
	if execenv.CursorMcpAuthSourceEnv != CursorMcpAuthSource {
		t.Fatalf("execenv.CursorMcpAuthSourceEnv = %q, agentenv.CursorMcpAuthSource = %q",
			execenv.CursorMcpAuthSourceEnv, CursorMcpAuthSource)
	}
	if !IsBlockedKey(execenv.CursorMcpAuthSourceEnv) {
		t.Fatalf("IsBlockedKey(%q) = false, want true", execenv.CursorMcpAuthSourceEnv)
	}
}

func TestIsBlockedKey(t *testing.T) {
	blocked := []string{
		"MULTICA_SERVER_URL",
		"multica_server_url",
		"HOME", "PATH", "USER", "SHELL", "TERM",
		"TMPDIR", "TMP", "TEMP",
		"CODEX_HOME", "REASONIX_STATE_HOME", "CURSOR_DATA_DIR",
		CursorMcpAuthSource, "OPENCLAW_CONFIG_PATH", "OPENCLAW_INCLUDE_ROOTS",
	}
	for _, key := range blocked {
		if !IsBlockedKey(key) {
			t.Errorf("IsBlockedKey(%q) = false, want true", key)
		}
	}

	allowed := []string{
		"GITLAB_TOKEN", "GIT_CONFIG_COUNT", "GIT_SSL_NO_VERIFY",
		"REQ2REL_MULTICA_TOKEN", "QWEN_API_KEY", "JENKINS_TOKEN",
	}
	for _, key := range allowed {
		if IsBlockedKey(key) {
			t.Errorf("IsBlockedKey(%q) = true, want false", key)
		}
	}
}
