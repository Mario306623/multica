package issueworkflow

import (
	"reflect"
	"testing"
)

func TestDeclaredCredentialKeys(t *testing.T) {
	texts := []string{
		"create the MR with {{credential:GITLAB_TOKEN}}",
		"merge through {{credential:GITLAB_API_URL}} and {{credential:GITLAB_TOKEN}}",
	}
	got := DeclaredCredentialKeys(texts...)
	want := []string{"GITLAB_TOKEN", "GITLAB_API_URL"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("declared keys = %v, want %v (first appearance, no duplicates)", got, want)
	}

	if keys := DeclaredCredentialKeys("plain $GITLAB_TOKEN", ""); len(keys) != 0 {
		t.Fatalf("an environment variable reference declares nothing, got %v", keys)
	}
	// A key the credential store would refuse never declares anything: it is
	// not a credential the workspace could ever hold.
	for _, text := range []string{
		"{{credential:}}",
		"{{credential:bad key}}",
		"{{credential:GIT-LAB}}",
		"{{credential:1TOKEN}}",
		"{{credential:GITLAB_TOKEN}",
	} {
		if keys := DeclaredCredentialKeys(text); len(keys) != 0 {
			t.Fatalf("%q must declare nothing, got %v", text, keys)
		}
	}
}

func TestHasCredentialPlaceholders(t *testing.T) {
	if !HasCredentialPlaceholders("plain text", "push with {{credential:GITLAB_TOKEN}}") {
		t.Fatal("a declaration in any text must be detected")
	}
	if HasCredentialPlaceholders("{{repo_url}}", "$GITLAB_TOKEN", "") {
		t.Fatal("only credential declarations count")
	}
}

func TestResolveCredentialPlaceholders(t *testing.T) {
	got := ResolveCredentialPlaceholders("MR via {{credential:GITLAB_TOKEN}} against {{credential:GITLAB_API_URL}}")
	want := "MR via $GITLAB_TOKEN against $GITLAB_API_URL"
	if got != want {
		t.Fatalf("resolved text = %q, want %q", got, want)
	}

	// The value never reaches the prompt — only the variable's name does — and a
	// token the pattern does not match stays verbatim for the gate to refuse.
	if got := ResolveCredentialPlaceholders("{{credential:bad key}}"); got != "{{credential:bad key}}" {
		t.Fatalf("malformed token = %q, want it verbatim", got)
	}
	if ResolveCredentialPlaceholders("") != "" {
		t.Fatal("empty text stays empty")
	}
	if got := ResolveCredentialPlaceholders("{{repo_url}}"); got != "{{repo_url}}" {
		t.Fatalf("repo placeholder = %q, want it untouched", got)
	}
}
