package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// RepoPlaceholderGap describes what a prospective run's text asks of the
// project's git repository and cannot get. HasRepo reports whether the project
// has a usable github_repo resource at all; Missing lists the placeholder
// tokens that resource cannot answer. The two states need different fixes
// under the project's Resources, so the refusal names the one that applies
// instead of collapsing both into "no repository".
type RepoPlaceholderGap struct {
	HasRepo bool
	Missing []string
}

// ProjectRepoMissingNotice returns the system-comment text for a run refused
// because the project cannot answer the repo placeholders its instructions
// name, written in locale. With a repository attached but a branch missing, it
// names the branch fields the project resource still lacks — the reader's fix
// is filling those in, not attaching another repository. An empty or
// unsupported locale renders English, the product default.
//
// projectID adds a shortcut to the project's Resources panel, where those
// fields are filled in. The link is site-relative and slug-less
// (`/projects/<id>`): the clients' link handler prepends the current workspace
// slug, so the notice keeps working after the workspace is renamed and needs
// no lookup here. An empty projectID — an issue with no project — leaves the
// notice as plain text, since there is no panel to open.
//
// The notice is the only place this refusal is explained, so it follows the
// reader: see RepoNoticeLocale for whose language that is.
func ProjectRepoMissingNotice(gap *RepoPlaceholderGap, locale, projectID string) string {
	copy := repoNoticeCopyFor(locale)
	notice := copy.noRepo
	if gap != nil && gap.HasRepo && len(gap.Missing) > 0 {
		tokens := make([]string, 0, len(gap.Missing))
		fields := make([]string, 0, len(gap.Missing))
		for _, token := range gap.Missing {
			tokens = append(tokens, "`"+token+"`")
			fields = append(fields, copy.field(token))
		}
		notice = fmt.Sprintf(copy.gap,
			strings.Join(tokens, " / "),
			strings.Join(fields, copy.listMissing),
			strings.Join(fields, copy.listFix))
	}
	if projectID == "" {
		return notice
	}
	return notice + "\n\n[" + copy.link + "](/projects/" + projectID + ")"
}

// RepoNoticeLocale resolves the language a refusal notice is written in: the
// member who triggered the change when there is one, otherwise the issue's
// creator. An agent actor, an unset profile language and a failed lookup all
// resolve to English — a cosmetic lookup never decides whether the run starts.
func (s *IssueService) RepoNoticeLocale(ctx context.Context, issue db.Issue, actorType, actorID string) string {
	var reader pgtype.UUID
	if actorType == "member" {
		if id, err := util.ParseUUID(actorID); err == nil {
			reader = id
		}
	}
	if locale := s.userLocale(ctx, reader); locale != "" {
		return locale
	}
	if issue.CreatorType == "member" {
		return s.userLocale(ctx, issue.CreatorID)
	}
	return ""
}

func (s *IssueService) userLocale(ctx context.Context, userID pgtype.UUID) string {
	if !userID.Valid {
		return ""
	}
	user, err := s.Queries.GetUser(ctx, userID)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(user.Language.String)
}

// createRunAgent resolves the agent a create-path run would use: the assignee,
// or a squad's leader. A read failure resolves to no agent, which both create
// gates treat as "nothing to judge" rather than as a refusal.
func (s *IssueService) createRunAgent(ctx context.Context, issue db.Issue) (db.Agent, bool) {
	var agentID pgtype.UUID
	switch issue.AssigneeType.String {
	case "agent":
		agentID = issue.AssigneeID
	case "squad":
		squad, err := s.Queries.GetSquadInWorkspace(ctx, db.GetSquadInWorkspaceParams{ID: issue.AssigneeID, WorkspaceID: issue.WorkspaceID})
		if err != nil {
			return db.Agent{}, false
		}
		agentID = squad.LeaderID
	default:
		return db.Agent{}, false
	}
	agent, err := s.Queries.GetAgent(ctx, agentID)
	if err != nil {
		return db.Agent{}, false
	}
	return agent, true
}

// createRunRepoGap is the create-path wrapper around the gate: it resolves the
// agent that would run (the assignee, or a squad's leader) and reports the
// project-repo placeholders the prospective run's text cannot resolve. Read
// failures on the assignee rows fail open, like the resource read in
// ProjectRepoGap.
func (s *IssueService) createRunRepoGap(ctx context.Context, issue db.Issue, stepInstructions string) *RepoPlaceholderGap {
	agent, ok := s.createRunAgent(ctx, issue)
	if !ok {
		return nil
	}
	return s.ProjectRepoGap(ctx, issue, stepInstructions, agent.Instructions)
}

// noteProjectRepoMissing leaves the refusal on the issue, in locale.
func (s *IssueService) noteProjectRepoMissing(ctx context.Context, issue db.Issue, gap *RepoPlaceholderGap, locale string) {
	s.noteSystemNotice(ctx, issue, ProjectRepoMissingNotice(gap, locale, util.UUIDToString(issue.ProjectID)), "project repo missing notice")
}

// noteSystemNotice leaves a refusal on the issue as a system comment and
// broadcasts it. Best-effort like noteRuntimeUnusable: the run is declined
// whether or not the note lands.
func (s *IssueService) noteSystemNotice(ctx context.Context, issue db.Issue, content, what string) {
	// author_type='system', author_id=zero UUID — the shape clients branch on.
	created, err := s.Queries.CreateComment(ctx, db.CreateCommentParams{
		ID:          dbid.NewV7(),
		IssueID:     issue.ID,
		WorkspaceID: issue.WorkspaceID,
		AuthorType:  "system",
		AuthorID:    pgtype.UUID{Valid: true},
		Content:     content,
		Type:        "system",
		ParentID:    pgtype.UUID{Valid: false},
	})
	if err != nil {
		slog.Warn(what+": create system comment failed",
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
