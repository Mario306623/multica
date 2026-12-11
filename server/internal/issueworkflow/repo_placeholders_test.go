package issueworkflow

import (
	"encoding/json"
	"testing"
)

func TestRepoFromResourceRef(t *testing.T) {
	t.Run("full repo", func(t *testing.T) {
		repo, ok := RepoFromResourceRef("github_repo", json.RawMessage(
			`{"url":" https://git.example.com/a/b.git ","work_branch":" dev ","base_branch":"main"}`))
		if !ok || repo.URL != "https://git.example.com/a/b.git" || repo.WorkBranch != "dev" || repo.BaseBranch != "main" {
			t.Fatalf("repo = %+v, ok = %v", repo, ok)
		}
	})
	t.Run("url only", func(t *testing.T) {
		repo, ok := RepoFromResourceRef("github_repo", json.RawMessage(`{"url":"https://git.example.com/a/b"}`))
		if !ok || repo.URL == "" || repo.WorkBranch != "" || repo.BaseBranch != "" {
			t.Fatalf("repo = %+v, ok = %v", repo, ok)
		}
	})
	t.Run("non-repo types", func(t *testing.T) {
		if _, ok := RepoFromResourceRef("local_directory", json.RawMessage(`{"url":"https://git.example.com/a/b"}`)); ok {
			t.Fatal("local_directory must not resolve to a project repo")
		}
		if _, ok := RepoFromResourceRef("github_repo", nil); ok {
			t.Fatal("empty ref must not resolve")
		}
	})
	t.Run("unusable refs", func(t *testing.T) {
		for _, ref := range []string{`{"url":""}`, `{"url":"   "}`, `not json`, `{}`} {
			if _, ok := RepoFromResourceRef("github_repo", json.RawMessage(ref)); ok {
				t.Fatalf("ref %s must not resolve", ref)
			}
		}
	})
}

func TestHasRepoPlaceholders(t *testing.T) {
	if !HasRepoPlaceholders("checkout {{repo_url}}", "plain text") {
		t.Fatal("{{repo_url}} across texts must be detected")
	}
	if !HasRepoPlaceholders("push to {{work_branch}}") {
		t.Fatal("{{work_branch}} must be detected")
	}
	if !HasRepoPlaceholders("merge into {{base_branch}}") {
		t.Fatal("{{base_branch}} must be detected")
	}
	if HasRepoPlaceholders("hard-coded https://git.example.com/a/b", "", "{{unknown}}") {
		t.Fatal("only the three repo tokens count")
	}
}

func TestUnresolvedRepoPlaceholders(t *testing.T) {
	texts := []string{"clone {{repo_url}} and push to {{work_branch}}", "MR target: {{base_branch}}"}
	full := &ProjectRepo{URL: "u", WorkBranch: "w", BaseBranch: "b"}

	if got := UnresolvedRepoPlaceholders(texts, full); len(got) != 0 {
		t.Fatalf("a complete repo resolves everything, got %v", got)
	}
	if got := UnresolvedRepoPlaceholders([]string{"no placeholders here"}, full); len(got) != 0 {
		t.Fatalf("absent tokens are never unresolved, got %v", got)
	}
	if got := UnresolvedRepoPlaceholders(texts, nil); len(got) != 3 {
		t.Fatalf("nil repo leaves all three tokens, got %v", got)
	}
	// A branch the text names but the row does not carry stays unresolved:
	// only repo_url is present here.
	partial := &ProjectRepo{URL: "u"}
	got := UnresolvedRepoPlaceholders(texts, partial)
	if len(got) != 2 || got[0] != PlaceholderWorkBranch || got[1] != PlaceholderBaseBranch {
		t.Fatalf("partial repo = %v, want the two branch tokens unresolved", got)
	}
}

func TestResolveRepoPlaceholders(t *testing.T) {
	repo := &ProjectRepo{URL: "https://git.example.com/a/b.git", WorkBranch: "feature", BaseBranch: "gray"}
	text := "multica repo checkout {{repo_url}}\ngit push origin {{work_branch}}\nMR target {{base_branch}}"
	got := ResolveRepoPlaceholders(text, repo)
	want := "multica repo checkout https://git.example.com/a/b.git\ngit push origin feature\nMR target gray"
	if got != want {
		t.Fatalf("resolved text =\n%s\nwant\n%s", got, want)
	}

	// Tokens the repo cannot answer stay verbatim — the gate, not the
	// renderer, is what keeps an unresolved run from starting.
	partial := ResolveRepoPlaceholders("{{repo_url}} {{base_branch}}", &ProjectRepo{URL: "u"})
	if partial != "u {{base_branch}}" {
		t.Fatalf("partial resolution = %q", partial)
	}
	if ResolveRepoPlaceholders("", repo) != "" {
		t.Fatal("empty text stays empty")
	}
	if got := ResolveRepoPlaceholders("{{repo_url}}", nil); got != "{{repo_url}}" {
		t.Fatalf("nil repo must leave the token verbatim, got %q", got)
	}
}
