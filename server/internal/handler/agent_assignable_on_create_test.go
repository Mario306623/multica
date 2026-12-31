package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestUpdateAgentAssignableOnCreate pins the create-task gate roundtrip: a new
// agent starts pickable, a PATCH turns the gate off, an unrelated PATCH keeps
// it off (COALESCE must not reset the column), and the response field lets the
// create-issue dialog filter the picker.
func TestUpdateAgentAssignableOnCreate(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	agentID := createHandlerTestAgent(t, "assignable-on-create agent", nil)

	stored := func() bool {
		t.Helper()
		var v bool
		if err := testPool.QueryRow(ctx, `SELECT assignable_on_create FROM agent WHERE id = $1`, agentID).Scan(&v); err != nil {
			t.Fatalf("read assignable_on_create: %v", err)
		}
		return v
	}

	patch := func(body map[string]any) AgentResponse {
		t.Helper()
		w := httptest.NewRecorder()
		req := withURLParam(newRequest(http.MethodPatch, "/api/agents/"+agentID, body), "id", agentID)
		testHandler.UpdateAgent(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("UpdateAgent(%v): expected 200, got %d: %s", body, w.Code, w.Body.String())
		}
		var resp AgentResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	if !stored() {
		t.Fatalf("new agent: expected assignable_on_create to default to true")
	}

	if resp := patch(map[string]any{"assignable_on_create": false}); resp.AssignableOnCreate {
		t.Errorf("toggle off: response assignable_on_create = %v, want false", resp.AssignableOnCreate)
	}
	if stored() {
		t.Errorf("toggle off: column still true in the database")
	}

	// An unrelated update must not silently re-open the gate.
	if resp := patch(map[string]any{"description": "unrelated edit"}); resp.AssignableOnCreate {
		t.Errorf("omitted field: response assignable_on_create = %v, want false", resp.AssignableOnCreate)
	}

	if resp := patch(map[string]any{"assignable_on_create": true}); !resp.AssignableOnCreate {
		t.Errorf("toggle on: response assignable_on_create = %v, want true", resp.AssignableOnCreate)
	}
	if !stored() {
		t.Errorf("toggle on: column still false in the database")
	}
}
