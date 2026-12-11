package service

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// ProjectRepoMissingNotice is the system-comment text left when a workflow run
// is refused because its instructions name the project's git repository
// ({{repo_url}} / {{work_branch}} / {{base_branch}}) and the issue's project
// has none attached. Like the runtime-unusable notice it exists so a status
// change that starts no run is not read as silence; the fix — attaching the
// repository in the project's resources — is something the reader can act on.
const ProjectRepoMissingNotice = "No run started: the step's or the agent's instructions reference the project's Git repository (`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`), but this issue's project has no Git repository attached (or none with the branch named). Attach one under the project's Resources, then move the issue out and back in to start the step."

// createRunPlaceholdersUnresolved is the create-path wrapper around the gate:
// it resolves the agent that would run (the assignee, or a squad's leader) and
// reports whether the prospective run's text carries project-repo placeholders
// the issue's project cannot resolve. Read failures on the assignee rows fail
// open, like the resource read in repoPlaceholdersUnresolved.
func (s *IssueService) createRunPlaceholdersUnresolved(ctx context.Context, issue db.Issue, stepInstructions string) bool {
	var agentID pgtype.UUID
	switch issue.AssigneeType.String {
	case "agent":
		agentID = issue.AssigneeID
	case "squad":
		squad, err := s.Queries.GetSquadInWorkspace(ctx, db.GetSquadInWorkspaceParams{ID: issue.AssigneeID, WorkspaceID: issue.WorkspaceID})
		if err != nil {
			return false
		}
		agentID = squad.LeaderID
	default:
		return false
	}
	agent, err := s.Queries.GetAgent(ctx, agentID)
	if err != nil {
		return false
	}
	return s.repoPlaceholdersUnresolved(ctx, issue, stepInstructions, agent.Instructions)
}

// noteProjectRepoMissing leaves the refusal on the issue. Best-effort like
// noteRuntimeUnusable: the run is declined whether or not the note lands.
func (s *IssueService) noteProjectRepoMissing(ctx context.Context, issue db.Issue) {
	// author_type='system', author_id=zero UUID — the shape clients branch on.
	created, err := s.Queries.CreateComment(ctx, db.CreateCommentParams{
		ID:          dbid.NewV7(),
		IssueID:     issue.ID,
		WorkspaceID: issue.WorkspaceID,
		AuthorType:  "system",
		AuthorID:    pgtype.UUID{Valid: true},
		Content:     ProjectRepoMissingNotice,
		Type:        "system",
		ParentID:    pgtype.UUID{Valid: false},
	})
	if err != nil {
		slog.Warn("project repo missing notice: create system comment failed",
			"error", err, "issue_id", util.UUIDToString(issue.ID))
		return
	}
	comment := created.Comment()
	if s.Bus == nil {
		return
	}
	s.Bus.Publish(events.Event{
		Type:        protocol.EventCommentCreated,
		WorkspaceID: util.UUIDToString(issue.WorkspaceID),
		ActorType:   "system",
		ActorID:     "",
		Payload: map[string]any{
			"comment": map[string]any{
				"id":          util.UUIDToString(comment.ID),
				"issue_id":    util.UUIDToString(comment.IssueID),
				"author_type": comment.AuthorType,
				"author_id":   util.UUIDToString(comment.AuthorID),
				"content":     comment.Content,
				"type":        comment.Type,
				"revision":    comment.Revision,
			},
			"issue_title":    issue.Title,
			"issue_revision": created.IssueRevision,
		},
	})
}
