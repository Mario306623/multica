package handler

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// personalSpaceTitle is the stored fallback for a personal-space project.
// Current clients render the label from i18n ("我的空间" / "My Space") using the
// project's personal_owner_id, so this text only reaches older clients that show
// the raw title.
const personalSpaceTitle = "我的空间"

// ensurePersonalSpaceProject returns the member's personal-space project in a
// workspace, creating it on first use. It is idempotent: the partial unique
// index from migration 800 makes a concurrent or repeated create resolve to a
// single row, so callers can invoke it from every join path and from the
// no-project issue default without coordinating.
//
// It runs on the caller's queries, which lets membership joins create it inside
// the same transaction as the member row (the member row must exist first: the
// owner is added through AddProjectMembers, which joins against member).
func (h *Handler) ensurePersonalSpaceProject(ctx context.Context, q *db.Queries, workspaceID, userID pgtype.UUID) (db.Project, error) {
	project, err := q.UpsertPersonalSpaceProject(ctx, db.UpsertPersonalSpaceProjectParams{
		WorkspaceID:     workspaceID,
		Title:           personalSpaceTitle,
		PersonalOwnerID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// A space already existed for this (workspace, user); read it back.
		return q.GetPersonalSpaceProject(ctx, db.GetPersonalSpaceProjectParams{
			WorkspaceID:     workspaceID,
			PersonalOwnerID: userID,
		})
	}
	if err != nil {
		return db.Project{}, err
	}
	// A freshly created space: its owner is its only member, which is what
	// keeps the private project visible to them and hidden from everyone else.
	if _, err := q.AddProjectMembers(ctx, db.AddProjectMembersParams{
		ProjectID:   project.ID,
		WorkspaceID: project.WorkspaceID,
		UserIds:     []pgtype.UUID{userID},
		AddedBy:     userID,
	}); err != nil {
		return db.Project{}, err
	}
	return project, nil
}
