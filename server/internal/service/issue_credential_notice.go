package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/multica-ai/multica/server/internal/issueworkflow"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// CredentialGap describes the workspace credentials a prospective run's text
// declares and the workspace stores no value for. Missing names the declared
// keys: the reader's fix is storing exactly those under the workspace's
// credentials, so the refusal names them instead of saying "a credential is
// missing".
type CredentialGap struct {
	Missing []string
}

// WorkspaceCredentialMissingNotice returns the system-comment text for a run
// refused because the workspace stores no value for a credential its
// instructions declare, written in locale.
//
// A key the workspace store no longer answers for at all gets its own paragraph
// and its own shortcut: telling the reader to add a credential that has moved
// would send them to a page that cannot fix the refusal.
//
// Both links are site-relative and slug-less (`/settings?tab=…`): the clients'
// link handler prepends the current workspace slug, so the notice keeps working
// after the workspace is renamed and needs no lookup here.
//
// The notice is the only place this refusal is explained, so it follows the
// reader: see RepoNoticeLocale for whose language that is.
func WorkspaceCredentialMissingNotice(gap *CredentialGap, locale string) string {
	copy := credentialNoticeCopyFor(locale)
	var stored, retired []string
	if gap != nil {
		for _, key := range gap.Missing {
			if key == issueworkflow.RetiredGitLabTokenKey {
				retired = append(retired, "`"+key+"`")
				continue
			}
			stored = append(stored, "`"+key+"`")
		}
	}

	var parts []string
	if len(stored) > 0 || len(retired) == 0 {
		parts = append(parts, fmt.Sprintf(copy.missing, strings.Join(stored, copy.list))+
			"\n\n["+copy.link+"](/settings?tab=credentials)")
	}
	if len(retired) > 0 {
		parts = append(parts, fmt.Sprintf(copy.retired, strings.Join(retired, copy.list))+
			"\n\n["+copy.retiredLink+"](/settings?tab=repositories)")
	}
	return strings.Join(parts, "\n\n")
}

// WorkspaceCredentialGap reports the workspace credentials the run would read
// — in the entered handoff step's instructions or in the running agent's own
// instructions — that the workspace stores no value for. A nil gap means the
// run may start. The text scan runs before any query, so text that declares no
// credential pays nothing here.
//
// A failed credential read fails open (the run proceeds): refusing on a
// transient error would leave a misleading "credential missing" notice on the
// issue and silently hold the pipeline, exactly like the project-repo gate.
//
// Only a workspace credential satisfies a declaration. An agent's own
// custom_env does not: the declaration exists so the secret lives in one place
// an admin can rotate, and a per-agent copy would hide a workspace that never
// got one.
func (s *IssueService) WorkspaceCredentialGap(ctx context.Context, issue db.Issue, stepInstructions, agentInstructions string) *CredentialGap {
	declared := issueworkflow.DeclaredCredentialKeys(stepInstructions, agentInstructions)
	if len(declared) == 0 {
		return nil
	}
	rows, err := s.Queries.ListWorkspaceCredentials(ctx, issue.WorkspaceID)
	if err != nil {
		slog.Warn("issue run gate: list workspace credentials failed; not gating declared credentials",
			"issue_id", util.UUIDToString(issue.ID), "error", err)
		return nil
	}
	stored := make(map[string]bool, len(rows))
	for _, row := range rows {
		if len(row.ValueSealed) > 0 || row.Value != "" {
			stored[row.Key] = true
		}
	}
	var missing []string
	for _, key := range declared {
		if !stored[key] {
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return &CredentialGap{Missing: missing}
}

// createRunCredentialGap is the create-path wrapper around the gate: it
// resolves the agent that would run (the assignee, or a squad's leader) and
// reports the credentials the prospective run's text declares and the workspace
// does not store. Read failures on the assignee rows fail open, like the
// credential read in WorkspaceCredentialGap.
func (s *IssueService) createRunCredentialGap(ctx context.Context, issue db.Issue, stepInstructions string) *CredentialGap {
	agent, ok := s.createRunAgent(ctx, issue)
	if !ok {
		return nil
	}
	return s.WorkspaceCredentialGap(ctx, issue, stepInstructions, agent.Instructions)
}

// noteWorkspaceCredentialMissing leaves the refusal on the issue, in locale.
// Best-effort like noteProjectRepoMissing: the run is declined whether or not
// the note lands.
func (s *IssueService) noteWorkspaceCredentialMissing(ctx context.Context, issue db.Issue, gap *CredentialGap, locale string) {
	s.noteSystemNotice(ctx, issue, WorkspaceCredentialMissingNotice(gap, locale), "workspace credential missing notice")
}
