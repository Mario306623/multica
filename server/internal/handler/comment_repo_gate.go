package handler

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/issueworkflow"
	"github.com/multica-ai/multica/server/internal/service"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// commentRunRepoGap reports the project-repo placeholders a comment-triggered
// run would read and the issue's project cannot resolve. It scans the same two
// texts the claim-time brief renders — the running agent's own instructions and
// the instructions of the workflow step the issue currently sits in.
//
// Comment triggers do not pass through WillEnqueueRun, so this is the only
// place that keeps a comment from starting an agent whose instructions still
// carry an unresolved `{{work_branch}}` / `{{base_branch}}`.
func (h *Handler) commentRunRepoGap(ctx context.Context, issue db.Issue, agent db.Agent) *service.RepoPlaceholderGap {
	return h.IssueService.ProjectRepoGap(ctx, issue, h.currentStepInstructions(ctx, issue), agent.Instructions)
}

// commentRunCredentialGap reports the workspace credentials a comment-triggered
// run would read and the workspace stores no value for. It scans the same two
// texts the claim-time brief renders.
//
// Comment triggers do not pass through WillEnqueueRun, so this is the only place
// that keeps a comment from starting an agent whose instructions declare a
// credential the workspace never got.
func (h *Handler) commentRunCredentialGap(ctx context.Context, issue db.Issue, agent db.Agent) *service.CredentialGap {
	return h.IssueService.WorkspaceCredentialGap(ctx, issue, h.currentStepInstructions(ctx, issue), agent.Instructions)
}

// commentNoticeLocale resolves the language a comment-triggered refusal is
// written in: the comment's author when a member wrote it, otherwise the
// issue's creator. A read failure falls through to the same creator fallback.
func (h *Handler) commentNoticeLocale(ctx context.Context, issue db.Issue, commentID pgtype.UUID) string {
	authorType, authorID := "", ""
	if commentID.Valid {
		if comment, err := h.Queries.GetComment(ctx, commentID); err == nil {
			authorType, authorID = comment.AuthorType, uuidToString(comment.AuthorID)
		}
	}
	return h.IssueService.RepoNoticeLocale(ctx, issue, authorType, authorID)
}

// currentStepInstructions returns the instructions of the workflow step the
// issue sits in right now, or "" when the issue has no project workflow step.
// A read failure renders as no step: the gate then judges the agent's own
// instructions alone rather than refusing on a transient error.
func (h *Handler) currentStepInstructions(ctx context.Context, issue db.Issue) string {
	if !issue.ProjectID.Valid {
		return ""
	}
	def, _, err := issueworkflow.ForProject(ctx, h.Queries, issue.WorkspaceID, issue.ProjectID)
	if err != nil || def == nil {
		return ""
	}
	step, ok := def.Step(issue.Status)
	if !ok {
		return ""
	}
	return step.Instructions
}
