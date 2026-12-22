package repocache

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	agentCoAuthorTrailer = "Co-authored-by: multica-agent <github@multica.ai>"
	aliceCoAuthorTrailer = "Co-authored-by: Alice <alice@example.com>"
	bobCoAuthorTrailer   = "Co-authored-by: Bob <bob@example.com>"
)

func TestOriginatorCoAuthorTrailer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		want   string
		person string
		email  string
	}{
		{
			name:   "plain identity",
			person: "Alice",
			email:  "alice@example.com",
			want:   aliceCoAuthorTrailer,
		},
		{
			name:   "surrounding whitespace is trimmed",
			person: "  Alice  ",
			email:  "  alice@example.com  ",
			want:   aliceCoAuthorTrailer,
		},
		{
			name:   "inner whitespace collapses",
			person: "Alice\t\tSmith",
			email:  "alice@example.com",
			want:   "Co-authored-by: Alice Smith <alice@example.com>",
		},
		{
			name:   "newline cannot forge a second trailer",
			person: "Mallory\n\nSigned-off-by: Someone <someone@example.com>",
			email:  "mallory@example.com",
			want:   "Co-authored-by: Mallory Signed-off-by: Someone someone@example.com <mallory@example.com>",
		},
		{
			name:   "angle brackets cannot close the address early",
			person: "Alice <evil@example.com>",
			email:  "alice@example.com",
			want:   "Co-authored-by: Alice evil@example.com <alice@example.com>",
		},
		{name: "missing name", email: "alice@example.com"},
		{name: "blank name", person: "   ", email: "alice@example.com"},
		{name: "missing email", person: "Alice"},
		{name: "email without at sign", person: "Alice", email: "alice.example.com"},
		{name: "email with two at signs", person: "Alice", email: "alice@@example.com"},
		{name: "email with empty local part", person: "Alice", email: "@example.com"},
		{name: "email with empty domain", person: "Alice", email: "alice@"},
		{name: "email with inner space", person: "Alice", email: "alice smith@example.com"},
		{name: "email with newline", person: "Alice", email: "alice@example.com\nCo-authored-by: Eve <eve@example.com>"},
		{name: "email with angle brackets", person: "Alice", email: "<alice@example.com>"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := originatorCoAuthorTrailer(tc.person, tc.email)
			if got != tc.want {
				t.Fatalf("originatorCoAuthorTrailer(%q, %q) = %q, want %q", tc.person, tc.email, got, tc.want)
			}
			if got != "" && strings.ContainsAny(got, "\r\n") {
				t.Fatalf("trailer %q spans more than one line", got)
			}
		})
	}
}

// TestCreateWorktreeAddsOriginatorCoAuthor covers the linked-worktree path: a
// commit made by the agent carries both the agent trailer and the trailer for
// the human who authorized the run.
func TestCreateWorktreeAddsOriginatorCoAuthor(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	result, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             t.TempDir(),
		AgentName:           "Test Agent",
		TaskID:              "c1000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
		OriginatorName:      "Alice",
		OriginatorEmail:     "alice@example.com",
	})
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v", err)
	}

	commitFile(t, result.Path, "test.txt", "hello\n")
	msg := commitMessage(t, result.Path)
	for _, want := range []string{agentCoAuthorTrailer, aliceCoAuthorTrailer} {
		if !strings.Contains(msg, want) {
			t.Errorf("commit message missing %q.\ngot:\n%s", want, msg)
		}
	}
}

// TestCreateWorktreeAddsOriginatorCoAuthorInIsolatedCheckout covers the
// isolated path, whose hook and git metadata live inside the task workdir
// instead of the shared bare cache.
func TestCreateWorktreeAddsOriginatorCoAuthorInIsolatedCheckout(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	result, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             t.TempDir(),
		AgentName:           "Test Agent",
		TaskID:              "c2000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
		IsolatedGitMetadata: true,
		OriginatorName:      "Alice",
		OriginatorEmail:     "alice@example.com",
	})
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v", err)
	}

	commitFile(t, result.Path, "test.txt", "hello\n")
	msg := commitMessage(t, result.Path)
	for _, want := range []string{agentCoAuthorTrailer, aliceCoAuthorTrailer} {
		if !strings.Contains(msg, want) {
			t.Errorf("commit message missing %q.\ngot:\n%s", want, msg)
		}
	}
}

// TestCreateWorktreeOmitsOriginatorCoAuthorWithoutOriginator pins the
// no-human case: a task nobody authorized must not invent an attribution.
func TestCreateWorktreeOmitsOriginatorCoAuthorWithoutOriginator(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	result, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             t.TempDir(),
		AgentName:           "Test Agent",
		TaskID:              "c3000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
	})
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v", err)
	}

	commitFile(t, result.Path, "test.txt", "hello\n")
	msg := commitMessage(t, result.Path)
	if !strings.Contains(msg, agentCoAuthorTrailer) {
		t.Errorf("commit message missing %q.\ngot:\n%s", agentCoAuthorTrailer, msg)
	}
	if strings.Count(msg, "Co-authored-by:") != 1 {
		t.Errorf("expected only the agent trailer.\ngot:\n%s", msg)
	}
}

// TestCreateWorktreeClearsOriginatorCoAuthorOnReuse covers the leak a reused
// checkout would otherwise cause: a later task nobody authorized must not keep
// crediting the human who authorized the task that created the checkout.
func TestCreateWorktreeClearsOriginatorCoAuthorOnReuse(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	workDir := t.TempDir()
	first, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             workDir,
		AgentName:           "Test Agent",
		TaskID:              "c4000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
		OriginatorName:      "Alice",
		OriginatorEmail:     "alice@example.com",
	})
	if err != nil {
		t.Fatalf("CreateWorktree (first task) failed: %v", err)
	}
	commitFile(t, first.Path, "first.txt", "first\n")
	if msg := commitMessage(t, first.Path); !strings.Contains(msg, aliceCoAuthorTrailer) {
		t.Fatalf("precondition: first commit missing %q.\ngot:\n%s", aliceCoAuthorTrailer, msg)
	}

	second, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             workDir,
		AgentName:           "Test Agent",
		TaskID:              "c5000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
	})
	if err != nil {
		t.Fatalf("CreateWorktree (second task) failed: %v", err)
	}
	if second.Path != first.Path {
		t.Fatalf("expected the checkout to be reused: got %q, want %q", second.Path, first.Path)
	}

	commitFile(t, second.Path, "second.txt", "second\n")
	msg := commitMessage(t, second.Path)
	if strings.Contains(msg, aliceCoAuthorTrailer) {
		t.Errorf("commit still credits the previous task's originator.\ngot:\n%s", msg)
	}
	if !strings.Contains(msg, agentCoAuthorTrailer) {
		t.Errorf("commit message missing %q.\ngot:\n%s", agentCoAuthorTrailer, msg)
	}
}

// TestCreateWorktreeRefreshesOriginatorCoAuthorOnReuse covers the same reuse
// with a different human: only the current task's originator is credited.
func TestCreateWorktreeRefreshesOriginatorCoAuthorOnReuse(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	workDir := t.TempDir()
	if _, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             workDir,
		AgentName:           "Test Agent",
		TaskID:              "c6000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
		OriginatorName:      "Alice",
		OriginatorEmail:     "alice@example.com",
	}); err != nil {
		t.Fatalf("CreateWorktree (first task) failed: %v", err)
	}

	second, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             workDir,
		AgentName:           "Test Agent",
		TaskID:              "c7000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
		OriginatorName:      "Bob",
		OriginatorEmail:     "bob@example.com",
	})
	if err != nil {
		t.Fatalf("CreateWorktree (second task) failed: %v", err)
	}

	commitFile(t, second.Path, "second.txt", "second\n")
	msg := commitMessage(t, second.Path)
	if strings.Contains(msg, aliceCoAuthorTrailer) {
		t.Errorf("commit still credits the previous task's originator.\ngot:\n%s", msg)
	}
	if !strings.Contains(msg, bobCoAuthorTrailer) {
		t.Errorf("commit message missing %q.\ngot:\n%s", bobCoAuthorTrailer, msg)
	}
}

// TestOriginatorCoAuthorNotDuplicated verifies the hook leaves a trailer the
// agent already wrote alone, the same way it does for its own.
func TestOriginatorCoAuthorNotDuplicated(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	result, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             t.TempDir(),
		AgentName:           "Test Agent",
		TaskID:              "c8000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: true,
		OriginatorName:      "Alice",
		OriginatorEmail:     "alice@example.com",
	})
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v", err)
	}

	if err := os.WriteFile(filepath.Join(result.Path, "test.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}
	runGitAuthored(t, result.Path, "add", ".")
	runGitAuthored(t, result.Path, "commit", "-m", "test commit\n\n"+aliceCoAuthorTrailer)

	msg := commitMessage(t, result.Path)
	if got := strings.Count(msg, aliceCoAuthorTrailer); got != 1 {
		t.Errorf("expected exactly 1 originator trailer, found %d.\ngot:\n%s", got, msg)
	}
	if got := strings.Count(msg, agentCoAuthorTrailer); got != 1 {
		t.Errorf("expected exactly 1 agent trailer, found %d.\ngot:\n%s", got, msg)
	}
}

// TestCreateWorktreeOmitsOriginatorCoAuthorWhenDisabled verifies the originator
// trailer follows the same workspace toggle as the agent trailer.
func TestCreateWorktreeOmitsOriginatorCoAuthorWhenDisabled(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	result, err := cache.CreateWorktree(WorktreeParams{
		WorkspaceID:         "ws-1",
		RepoURL:             sourceRepo,
		WorkDir:             t.TempDir(),
		AgentName:           "Test Agent",
		TaskID:              "c9000000-0000-0000-0000-000000000000",
		CoAuthoredByEnabled: false,
		OriginatorName:      "Alice",
		OriginatorEmail:     "alice@example.com",
	})
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v", err)
	}

	commitFile(t, result.Path, "test.txt", "hello\n")
	msg := commitMessage(t, result.Path)
	if strings.Contains(msg, "Co-authored-by:") {
		t.Errorf("commit unexpectedly carries a Co-authored-by trailer.\ngot:\n%s", msg)
	}
}

func commitFile(t *testing.T, repoPath, name, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repoPath, name), []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	runGitAuthored(t, repoPath, "add", ".")
	runGitAuthored(t, repoPath, "commit", "-m", "test commit")
}

func commitMessage(t *testing.T, repoPath string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repoPath, "log", "-1", "--format=%B").Output()
	if err != nil {
		t.Fatalf("git log failed: %v", err)
	}
	return string(out)
}
