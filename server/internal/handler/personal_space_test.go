package handler

import (
	"context"
	"testing"
)

// TestEnsurePersonalSpaceProjectIdempotent covers the join-time default: the
// helper creates one private personal space per member, records the owner as a
// project member, and is safe to call repeatedly (the migration backfill, the
// three join entry points and the CreateIssue fallback all rely on this).
func TestEnsurePersonalSpaceProjectIdempotent(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	userID := dbfx.User(t, "personal space owner", "ps-idempotent@multica.ai")
	dbfx.Member(t, testWorkspaceID, userID, "member")

	space, err := testHandler.ensurePersonalSpaceProject(ctx, testHandler.Queries, parseUUID(testWorkspaceID), parseUUID(userID))
	if err != nil {
		t.Fatalf("ensurePersonalSpaceProject: %v", err)
	}
	if !space.PersonalOwnerID.Valid {
		t.Fatal("personal space must carry personal_owner_id")
	}
	if space.Visibility != "private" {
		t.Fatalf("personal space visibility = %q, want private", space.Visibility)
	}

	second, err := testHandler.ensurePersonalSpaceProject(ctx, testHandler.Queries, parseUUID(testWorkspaceID), parseUUID(userID))
	if err != nil {
		t.Fatalf("ensurePersonalSpaceProject (repeat): %v", err)
	}
	if second.ID != space.ID {
		t.Fatalf("repeat returned a different space: %x != %x", second.ID.Bytes, space.ID.Bytes)
	}

	if n := dbfx.Count(t,
		`SELECT count(*) FROM project WHERE workspace_id = $1 AND personal_owner_id = $2`,
		space.WorkspaceID.Bytes, space.PersonalOwnerID.Bytes); n != 1 {
		t.Fatalf("personal space projects = %d, want exactly 1", n)
	}
	if n := dbfx.Count(t,
		`SELECT count(*) FROM project_member WHERE project_id = $1 AND user_id = $2`,
		space.ID.Bytes, space.PersonalOwnerID.Bytes); n != 1 {
		t.Fatalf("owner project_member rows = %d, want exactly 1", n)
	}
}

// TestEnsurePersonalSpaceProjectPerMember asserts each member gets their own
// space, so one member never files into another's personal space.
func TestEnsurePersonalSpaceProjectPerMember(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	a := dbfx.User(t, "personal A", "ps-a@multica.ai")
	b := dbfx.User(t, "personal B", "ps-b@multica.ai")
	dbfx.Member(t, testWorkspaceID, a, "member")
	dbfx.Member(t, testWorkspaceID, b, "member")

	sa, err := testHandler.ensurePersonalSpaceProject(ctx, testHandler.Queries, parseUUID(testWorkspaceID), parseUUID(a))
	if err != nil {
		t.Fatalf("space A: %v", err)
	}
	sb, err := testHandler.ensurePersonalSpaceProject(ctx, testHandler.Queries, parseUUID(testWorkspaceID), parseUUID(b))
	if err != nil {
		t.Fatalf("space B: %v", err)
	}
	if sa.ID == sb.ID {
		t.Fatal("each member must have their own personal space")
	}
}
