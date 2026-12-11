package handler

import (
	"net/http"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/dispatch"
	"github.com/multica-ai/multica/server/internal/testutil"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// Status scoping: a quick action may declare the issue statuses it belongs to,
// so a stage-bound preset stops offering itself on stages it cannot complete.
//
// The client hides non-matching actions, but the gate lives here because a
// stale catalog, the CLI, and any caller that hits /run directly would otherwise
// still dispatch an agent for a stage the author excluded.

func TestNormalizeQuickActionStatusKeys(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      []string
		want    []string
		wantErr bool
	}{
		{"nil means unscoped", nil, []string{}, false},
		{"empty stays empty", []string{}, []string{}, false},
		{"trimmed and lowercased", []string{" In_Review "}, []string{"in_review"}, false},
		{"duplicates collapse", []string{"in_review", "IN_REVIEW"}, []string{"in_review"}, false},
		{"blank entries dropped", []string{"", "  ", "releasing"}, []string{"releasing"}, false},
		{"order preserved", []string{"releasing", "in_review"}, []string{"releasing", "in_review"}, false},
		// Storage shape, not issuestatus.ValidateKey: built-in keys like
		// in_review are the feature's main use case and that guard refuses them.
		{"hyphen cannot equal a stored key", []string{"in-review"}, nil, true},
		{"leading underscore rejected", []string{"_review"}, nil, true},
		{"over-long key rejected", []string{strings.Repeat("x", 33)}, nil, true},
		{"space inside rejected", []string{"in review"}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeQuickActionStatusKeys(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected %v to be rejected", tc.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected %v to be accepted, got %v", tc.in, err)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("normalize(%v) = %v, want %v", tc.in, got, tc.want)
			}
			// The column is NOT NULL: a nil slice would write SQL NULL.
			if got == nil {
				t.Fatalf("normalize(%v) returned a nil slice", tc.in)
			}
		})
	}
}

func TestNormalizeQuickActionStatusKeysCapsTheList(t *testing.T) {
	atLimit := make([]string, maxQuickActionStatusKeys)
	for i := range atLimit {
		atLimit[i] = string(rune('a'+i)) + "_status"
	}
	if _, err := normalizeQuickActionStatusKeys(atLimit); err != nil {
		t.Fatalf("%d keys must be accepted, got %v", len(atLimit), err)
	}
	over := append(append([]string{}, atLimit...), "one_more")
	if _, err := normalizeQuickActionStatusKeys(over); err == nil {
		t.Fatal("more than the cap must be rejected")
	}
	// Duplicates collapse before the cap applies, so a noisy client cannot be
	// pushed over the limit by repeating the same key.
	repeated := make([]string, maxQuickActionStatusKeys+4)
	for i := range repeated {
		repeated[i] = "in_review"
	}
	if _, err := normalizeQuickActionStatusKeys(repeated); err != nil {
		t.Fatalf("duplicates must not trip the cap, got %v", err)
	}
}

func TestQuickActionAppliesToStatus(t *testing.T) {
	for _, tc := range []struct {
		name        string
		statusKeys  []string
		issueStatus string
		want        bool
	}{
		{"unscoped shows everywhere", nil, "todo", true},
		{"empty shows everywhere", []string{}, "in_review", true},
		{"matching key shows", []string{"in_review"}, "in_review", true},
		{"other key hides", []string{"in_review"}, "todo", false},
		{"one of several matches", []string{"in_review", "releasing"}, "releasing", true},
		// A deleted custom status leaves a key that matches nothing, which is the
		// intended degradation: hidden, not wrongly offered everywhere.
		{"stale key hides", []string{"gone_status"}, "todo", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			qa := db.QuickAction{StatusKeys: tc.statusKeys}
			if got := quickActionAppliesToStatus(qa, tc.issueStatus); got != tc.want {
				t.Fatalf("appliesToStatus(%v, %q) = %v, want %v", tc.statusKeys, tc.issueStatus, got, tc.want)
			}
		})
	}
}

// The scope round-trips through both write paths, and an omitted field is
// distinct from an empty list: the first preserves the scope, the second clears
// it back to "any status".
func TestQuickActionStatusKeysRoundTrip(t *testing.T) {
	var action QuickActionResponse
	testutil.Call(t, testHandler.CreateQuickAction, newRequest(http.MethodPost, "/api/quick-actions", map[string]any{
		"name": "Scoped create", "prompt": "check it", "visibility": "private",
		"status_keys": []string{"IN_REVIEW", "in_review", "releasing"},
	})).Want(http.StatusCreated).JSON(&action)
	dbfx.Cleanup(t, `DELETE FROM quick_action WHERE id = $1`, action.ID)

	if strings.Join(action.StatusKeys, ",") != "in_review,releasing" {
		t.Fatalf("create must normalize the scope, got %v", action.StatusKeys)
	}

	patch := func(body map[string]any) QuickActionResponse {
		t.Helper()
		var out QuickActionResponse
		testutil.Call(t, testHandler.UpdateQuickAction, testutil.WithURLParams(
			newRequest(http.MethodPatch, "/api/quick-actions/"+action.ID, body), "id", action.ID,
		)).Want(http.StatusOK).JSON(&out)
		return out
	}

	// Unrelated field, so the scope must survive.
	if got := patch(map[string]any{"description": "still scoped"}); strings.Join(got.StatusKeys, ",") != "in_review,releasing" {
		t.Fatalf("an update without status_keys must preserve the scope, got %v", got.StatusKeys)
	}
	if got := patch(map[string]any{"status_keys": []string{}}); len(got.StatusKeys) != 0 {
		t.Fatalf("an explicit empty list must clear the scope, got %v", got.StatusKeys)
	}
	if got := patch(map[string]any{"status_keys": []string{"releasing"}}); strings.Join(got.StatusKeys, ",") != "releasing" {
		t.Fatalf("re-scoping must write the new list, got %v", got.StatusKeys)
	}

	// Bad keys are refused rather than stored as a never-matching scope.
	testutil.Call(t, testHandler.UpdateQuickAction, testutil.WithURLParams(
		newRequest(http.MethodPatch, "/api/quick-actions/"+action.ID, map[string]any{
			"status_keys": []string{"in-review"},
		}), "id", action.ID,
	)).Want(http.StatusBadRequest)
	if got := patch(map[string]any{"description": "unchanged scope"}); strings.Join(got.StatusKeys, ",") != "releasing" {
		t.Fatalf("a refused scope update must leave the stored list alone, got %v", got.StatusKeys)
	}
}

func TestQuickActionRunAndRenderRefuseNonMatchingStatus(t *testing.T) {
	// Invocable by every member, so a 403 from the permission gate can never be
	// mistaken for the status gate passing or failing.
	runtimeID := dbfx.Runtime(t, "status scope runtime")
	agentID := dbfx.Agent(t, "Status scope agent", runtimeID, testutil.Cols{
		"visibility": "workspace", "permission_mode": "public_to",
	})
	dbfx.InsertNoID(t, "agent_invocation_target", testutil.Cols{
		"agent_id": agentID, "target_type": "workspace", "target_id": testWorkspaceID,
	}, "agent_id = $1 AND target_type = 'workspace' AND target_id = $2", agentID, testWorkspaceID)

	var action QuickActionResponse
	testutil.Call(t, testHandler.CreateQuickAction, newRequest(http.MethodPost, "/api/quick-actions", map[string]any{
		"name": "Confirm acceptance", "prompt": "the customer accepted this",
		"visibility": "private", "assignee_type": "agent", "assignee_id": agentID,
		"status_keys": []string{"in_review"},
	})).Want(http.StatusCreated).JSON(&action)
	dbfx.Cleanup(t, `DELETE FROM quick_action WHERE id = $1`, action.ID)

	request := func(issueID, suffix string) *http.Request {
		return testutil.WithURLParams(
			newRequest(http.MethodPost, "/api/issues/"+issueID+"/quick-actions/"+action.ID+suffix, nil),
			"id", issueID, "quickActionId", action.ID,
		)
	}

	// The refusal must be silent in the data too: a prompt addressed to a stage
	// that was excluded should not linger on the issue.
	t.Run("run refuses", func(t *testing.T) {
		issueID := dbfx.Issue(t, "Scope refused run", testutil.Cols{"status": "todo"})
		dbfx.Cleanup(t, `DELETE FROM comment WHERE issue_id = $1`, issueID)
		dbfx.Cleanup(t, `DELETE FROM agent_task_queue WHERE issue_id = $1`, issueID)

		resp := testutil.Call(t, testHandler.RunQuickAction, request(issueID, "/run"))
		if got := resp.Want(http.StatusConflict).Map()["reason_code"]; got != string(dispatch.ReasonIssueStatusNotApplicable) {
			t.Fatalf("reason_code = %v, want issue_status_not_applicable: %s", got, resp.Text())
		}
		if n := commentsOn(t, issueID); n != 0 {
			t.Fatalf("refused quick action left %d comment(s) on the issue", n)
		}
	})

	t.Run("render refuses", func(t *testing.T) {
		issueID := dbfx.Issue(t, "Scope refused render", testutil.Cols{"status": "todo"})
		dbfx.Cleanup(t, `DELETE FROM comment WHERE issue_id = $1`, issueID)

		resp := testutil.Call(t, testHandler.RenderQuickAction, request(issueID, "/render"))
		if got := resp.Want(http.StatusConflict).Map()["reason_code"]; got != string(dispatch.ReasonIssueStatusNotApplicable) {
			t.Fatalf("reason_code = %v, want issue_status_not_applicable: %s", got, resp.Text())
		}
	})

	// Positive control: without this, both halves above would pass on a fixture
	// that the status gate never had a chance to reach.
	t.Run("matching status is admitted", func(t *testing.T) {
		issueID := dbfx.Issue(t, "Scope admitted", testutil.Cols{"status": "in_review"})
		dbfx.Cleanup(t, `DELETE FROM comment WHERE issue_id = $1`, issueID)
		dbfx.Cleanup(t, `DELETE FROM agent_task_queue WHERE issue_id = $1`, issueID)

		var comment CommentResponse
		testutil.Call(t, testHandler.RunQuickAction, request(issueID, "/run")).Want(http.StatusCreated).JSON(&comment)
		if comment.ID == "" || comment.IssueID != issueID {
			t.Fatalf("expected a comment on the matching issue, got %+v", comment)
		}
	})

	// Unscoped actions keep working on every stage, which is what every row
	// written before migration 763 is.
	t.Run("unscoped action runs anywhere", func(t *testing.T) {
		var open QuickActionResponse
		testutil.Call(t, testHandler.CreateQuickAction, newRequest(http.MethodPost, "/api/quick-actions", map[string]any{
			"name": "No scope", "prompt": "take a look", "visibility": "private",
		})).Want(http.StatusCreated).JSON(&open)
		dbfx.Cleanup(t, `DELETE FROM quick_action WHERE id = $1`, open.ID)
		if len(open.StatusKeys) != 0 {
			t.Fatalf("a create without status_keys must store an empty scope, got %v", open.StatusKeys)
		}

		issueID := dbfx.Issue(t, "Unscoped run", testutil.Cols{"status": "backlog"})
		dbfx.Cleanup(t, `DELETE FROM comment WHERE issue_id = $1`, issueID)
		dbfx.Cleanup(t, `DELETE FROM agent_task_queue WHERE issue_id = $1`, issueID)

		testutil.Call(t, testHandler.RunQuickAction, testutil.WithURLParams(
			newRequest(http.MethodPost, "/api/issues/"+issueID+"/quick-actions/"+open.ID+"/run", nil),
			"id", issueID, "quickActionId", open.ID,
		)).Want(http.StatusCreated)
	})
}
