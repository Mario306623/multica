// Package agentenv holds the environment variable names an agent process must
// never receive from user configuration: the daemon's own MULTICA_* variables
// and the system paths the runtime owns.
//
// One rule, two callers: the daemon drops these keys when it layers custom env
// onto a child process, and the server refuses to store them as a workspace
// credential. A credential the daemon would silently drop is worse than one
// the server rejects, because the admin would see it saved and the agent would
// run without it.
package agentenv

import "strings"

// CursorMcpAuthSource mirrors execenv.CursorMcpAuthSourceEnv. It is duplicated
// here so this package stays free of the daemon's dependencies; the two are
// checked against each other by TestReservedKeysMatchExecenv.
const CursorMcpAuthSource = "CURSOR_MCP_AUTH_SOURCE"

// reservedKeys are the exact names (upper-cased) a user may not set.
var reservedKeys = map[string]bool{
	"HOME":                    true,
	"PATH":                    true,
	"USER":                    true,
	"SHELL":                   true,
	"TERM":                    true,
	"TMPDIR":                  true,
	"TMP":                     true,
	"TEMP":                    true,
	"CODEX_HOME":              true,
	"REASONIX_STATE_HOME":     true,
	"CURSOR_DATA_DIR":         true,
	CursorMcpAuthSource:       true,
	"OPENCLAW_CONFIG_PATH":    true,
	"OPENCLAW_INCLUDE_ROOTS":  true,
}

// IsBlockedKey reports whether key must not be set from user-configured env.
func IsBlockedKey(key string) bool {
	upper := strings.ToUpper(key)
	if strings.HasPrefix(upper, "MULTICA_") {
		return true
	}
	return reservedKeys[upper]
}
