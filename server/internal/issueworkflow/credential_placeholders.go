package issueworkflow

import (
	"regexp"
	"strings"
)

// Workspace-credential declarations in workflow-authored text. A step's or an
// agent's instructions name the workspace credential a run needs by writing
// {{credential:KEY}} instead of assuming the variable happens to be set. The
// declaration does two things:
//
//   - it gates dispatch: a run whose text declares a credential the workspace
//     stores no value for is never started (the dispatch predicate declines it
//     and leaves a notice pointing at the workspace's credentials);
//   - it renders as the environment variable reference `$KEY` in the text the
//     agent finally reads.
//
// The value never enters authored text: the daemon injects workspace
// credentials into the agent process environment, and the renderer only ever
// writes the variable's name.
const (
	credentialTokenPrefix = "{{credential:"
	credentialTokenSuffix = "}}"
)

// RetiredGitLabTokenKey is the workspace credential the per-repository git
// credentials replaced. Git authenticates each repository from the token stored
// for that repository, so a workspace no longer holds a GITLAB_TOKEN a run can
// declare; a declaration that still names it is refused and points at the
// repository's own credential instead.
const RetiredGitLabTokenKey = "GITLAB_TOKEN"

// credentialToken matches one declaration and captures its key. The key is
// constrained to what the credential store accepts as an environment variable
// name, so a malformed token (a space, a dash, an empty key) never matches: it
// is left verbatim and never gates a run.
var credentialToken = regexp.MustCompile(`\{\{credential:([A-Za-z_][A-Za-z0-9_]*)\}\}`)

// CredentialPlaceholderFor returns the declaration token for key.
func CredentialPlaceholderFor(key string) string {
	return credentialTokenPrefix + key + credentialTokenSuffix
}

// HasCredentialPlaceholders reports whether any of the texts declares a
// workspace credential.
func HasCredentialPlaceholders(texts ...string) bool {
	for _, text := range texts {
		if credentialToken.MatchString(text) {
			return true
		}
	}
	return false
}

// DeclaredCredentialKeys lists the credential keys the texts declare, in order
// of first appearance and without duplicates. An empty result means no text
// declares a credential, so a gate can decide a run may start without reading
// anything.
func DeclaredCredentialKeys(texts ...string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, text := range texts {
		for _, match := range credentialToken.FindAllStringSubmatch(text, -1) {
			key := match[1]
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

// ResolveCredentialPlaceholders renders every declaration as the environment
// variable reference the agent reads: {{credential:GITLAB_TOKEN}} becomes
// $GITLAB_TOKEN. A token the pattern does not match stays verbatim — the gate,
// not the renderer, is what keeps such a run from starting.
func ResolveCredentialPlaceholders(text string) string {
	if text == "" || !strings.Contains(text, credentialTokenPrefix) {
		return text
	}
	return credentialToken.ReplaceAllString(text, "$$$1")
}
