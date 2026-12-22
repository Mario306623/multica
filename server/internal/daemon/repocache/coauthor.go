package repocache

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// originatorCoAuthorFile is the per-checkout file the daemon writes with the
// Co-authored-by trailer for the human who authorized the current run. It
// lives in the checkout's own git directory — a linked worktree's admin dir
// under the bare cache, or an isolated checkout's .git — so two checkouts of
// the same repository never share one, and a checkout reused by a later task
// is refreshed (or cleared) by that task's own CreateWorktree call.
//
// The prepare-commit-msg hook reads it at commit time instead of trusting
// anything baked into the hook script, which is installed once per repository
// and outlives every checkout that created it.
const originatorCoAuthorFile = "multica-coauthor"

// originatorCoAuthorTrailer renders the trailer line for a human originator,
// or "" when the identity cannot be expressed as one.
//
// A trailer is a single line of `Name <email>`; anything that could break out
// of that shape — a newline forging a second trailer, an angle bracket closing
// the address early — is dropped rather than escaped, because a malformed
// identity is not worth a mangled commit message.
func originatorCoAuthorTrailer(name, email string) string {
	name = sanitizeCoAuthorName(name)
	email = sanitizeCoAuthorEmail(email)
	if name == "" || email == "" {
		return ""
	}
	return fmt.Sprintf("Co-authored-by: %s <%s>", name, email)
}

// sanitizeCoAuthorName folds a display name into a single-line trailer name:
// control characters and angle brackets are dropped, every whitespace run
// collapses to one space, and the result is trimmed.
func sanitizeCoAuthorName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '<' || r == '>':
		case unicode.IsSpace(r) || unicode.IsControl(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// sanitizeCoAuthorEmail accepts only an address that is already a plain
// `local@domain` token: no whitespace, no angle brackets, no separators that
// would split the trailer, and exactly one "@" with both sides non-empty.
func sanitizeCoAuthorEmail(email string) string {
	email = strings.TrimSpace(email)
	if email == "" || strings.ContainsAny(email, "<>,") {
		return ""
	}
	for _, r := range email {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return ""
		}
	}
	if strings.Count(email, "@") != 1 {
		return ""
	}
	local, domain, _ := strings.Cut(email, "@")
	if local == "" || domain == "" {
		return ""
	}
	return email
}

// applyOriginatorCoAuthorContext publishes the current run's originator for
// this checkout, or clears the previous run's when this task has none.
//
// Clearing matters as much as publishing: a reused checkout would otherwise
// keep attributing every later commit to whoever authorized the task that
// first created it.
func (c *Cache) applyOriginatorCoAuthorContext(ctx context.Context, checkoutPath string, params WorktreeParams) {
	path, err := checkoutGitDirFileContext(ctx, checkoutPath, originatorCoAuthorFile)
	if err != nil {
		c.logger.Warn("repo checkout: resolve originator co-author path failed (non-fatal)", "error", err)
		return
	}

	trailer := originatorCoAuthorTrailer(params.OriginatorName, params.OriginatorEmail)
	if trailer == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			c.logger.Warn("repo checkout: clear originator co-author failed (non-fatal)", "error", err)
		}
		return
	}
	if err := publishFileAtomically(path, trailer+"\n", 0o600); err != nil {
		c.logger.Warn("repo checkout: publish originator co-author failed (non-fatal)", "error", err)
	}
}

// checkoutGitDirFileContext resolves name inside a checkout's own git
// directory — the linked worktree's admin dir for a linked worktree, the
// checkout's .git for an isolated one.
func checkoutGitDirFileContext(ctx context.Context, checkoutPath, name string) (string, error) {
	out, err := runGitOutputContext(ctx, "-C", checkoutPath, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", fmt.Errorf("resolve git dir: %w", err)
	}
	gitDir := strings.TrimSpace(string(out))
	if gitDir == "" {
		return "", fmt.Errorf("resolve git dir: empty result")
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(checkoutPath, gitDir)
	}
	return filepath.Join(gitDir, name), nil
}
