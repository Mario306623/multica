package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/agentsecret"
)

// Workspace credentials are workspace-wide secrets, so the tests here care
// about three things above all: a value never travels in a list response, a
// reveal is always audited, and nobody below owner/admin — least of all an
// agent run — can read or rotate them.

const workspaceCredentialTestPrefix = "WC_TEST_"

func cleanupWorkspaceCredentialKeys(t *testing.T, keys ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, key := range keys {
			testPool.Exec(context.Background(),
				`DELETE FROM workspace_credential WHERE workspace_id = $1 AND key = $2`,
				testWorkspaceID, key)
		}
	})
}

func workspaceCredentialRequest(userID, method, path string, body any, params ...string) *http.Request {
	return withURLParams(newRequestAs(userID, method, path, body), params...)
}

func putWorkspaceCredential(t *testing.T, userID, key, value string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	testHandler.UpsertWorkspaceCredential(w, workspaceCredentialRequest(
		userID, http.MethodPut,
		"/api/workspaces/"+testWorkspaceID+"/credentials/"+key,
		map[string]any{"value": value},
		"id", testWorkspaceID, "key", key))
	return w
}

func TestWorkspaceCredentials_ListHidesValuesAndRevealIsAudited(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	enableAgentSecretsForTest(t, 0x21)

	const key, secret = workspaceCredentialTestPrefix + "GITLAB_TOKEN", "glpat-secret-value-0001"
	cleanupWorkspaceCredentialKeys(t, key)

	w := putWorkspaceCredential(t, testUserID, key, secret)
	if w.Code != http.StatusOK {
		t.Fatalf("upsert: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Fatalf("upsert response must not echo the value: %s", w.Body.String())
	}

	// At rest the value is sealed: the plaintext column carries the
	// placeholder and the ciphertext does not contain the secret.
	var plain string
	var sealed []byte
	if err := testPool.QueryRow(ctx,
		`SELECT value, value_sealed FROM workspace_credential WHERE workspace_id = $1 AND key = $2`,
		testWorkspaceID, key).Scan(&plain, &sealed); err != nil {
		t.Fatalf("read stored credential: %v", err)
	}
	if plain != "" {
		t.Errorf("plaintext column = %q; want the placeholder", plain)
	}
	if len(sealed) == 0 {
		t.Fatal("sealed column is empty")
	}
	assertNoPlaintext(t, "sealed column", sealed, secret)

	w = httptest.NewRecorder()
	testHandler.ListWorkspaceCredentials(w, workspaceCredentialRequest(
		testUserID, http.MethodGet, "/api/workspaces/"+testWorkspaceID+"/credentials", nil,
		"id", testWorkspaceID))
	if w.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Fatalf("list response must not carry the value: %s", w.Body.String())
	}
	var list WorkspaceCredentialListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	var found bool
	for _, credential := range list.Credentials {
		if credential.Key != key {
			continue
		}
		found = true
		if !credential.HasValue {
			t.Error("has_value must be true for a stored credential")
		}
	}
	if !found {
		t.Fatalf("list does not contain %s: %+v", key, list.Credentials)
	}

	w = httptest.NewRecorder()
	testHandler.RevealWorkspaceCredential(w, workspaceCredentialRequest(
		testUserID, http.MethodPost,
		"/api/workspaces/"+testWorkspaceID+"/credentials/"+key+"/reveal", nil,
		"id", testWorkspaceID, "key", key))
	if w.Code != http.StatusOK {
		t.Fatalf("reveal: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var revealed WorkspaceCredentialValueResponse
	if err := json.Unmarshal(w.Body.Bytes(), &revealed); err != nil {
		t.Fatalf("decode reveal: %v", err)
	}
	if revealed.Value != secret {
		t.Fatalf("reveal value = %q; want the stored secret", revealed.Value)
	}

	var actorID, details string
	if err := testPool.QueryRow(ctx, `
		SELECT actor_id::text, details::text FROM activity_log
		WHERE workspace_id = $1 AND action = 'workspace_credential_revealed' AND details->>'key' = $2
		ORDER BY created_at DESC LIMIT 1
	`, testWorkspaceID, key).Scan(&actorID, &details); err != nil {
		t.Fatalf("expected a workspace_credential_revealed audit row: %v", err)
	}
	if actorID != testUserID {
		t.Errorf("audit actor_id = %s; want the acting admin %s", actorID, testUserID)
	}
	if strings.Contains(details, secret) {
		t.Errorf("audit details must not contain the value, got: %s", details)
	}
}

func TestWorkspaceCredentials_RotateAndDeleteAreAudited(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()

	const key = workspaceCredentialTestPrefix + "JENKINS_TOKEN"
	cleanupWorkspaceCredentialKeys(t, key)

	for _, value := range []string{"first-value-0001", "rotated-value-0002"} {
		if w := putWorkspaceCredential(t, testUserID, key, value); w.Code != http.StatusOK {
			t.Fatalf("upsert %q: expected 200, got %d: %s", value, w.Code, w.Body.String())
		}
	}

	var updated int
	if err := testPool.QueryRow(ctx, `
		SELECT count(*) FROM activity_log
		WHERE workspace_id = $1 AND action = 'workspace_credential_updated' AND details->>'key' = $2
	`, testWorkspaceID, key).Scan(&updated); err != nil {
		t.Fatalf("count update audit rows: %v", err)
	}
	if updated != 2 {
		t.Errorf("workspace_credential_updated rows = %d; want one per write", updated)
	}

	w := httptest.NewRecorder()
	testHandler.RevealWorkspaceCredential(w, workspaceCredentialRequest(
		testUserID, http.MethodPost,
		"/api/workspaces/"+testWorkspaceID+"/credentials/"+key+"/reveal", nil,
		"id", testWorkspaceID, "key", key))
	if w.Code != http.StatusOK {
		t.Fatalf("reveal after rotate: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var revealed WorkspaceCredentialValueResponse
	if err := json.Unmarshal(w.Body.Bytes(), &revealed); err != nil {
		t.Fatalf("decode reveal: %v", err)
	}
	if revealed.Value != "rotated-value-0002" {
		t.Fatalf("reveal value = %q; want the rotated one", revealed.Value)
	}

	w = httptest.NewRecorder()
	testHandler.DeleteWorkspaceCredential(w, workspaceCredentialRequest(
		testUserID, http.MethodDelete,
		"/api/workspaces/"+testWorkspaceID+"/credentials/"+key, nil,
		"id", testWorkspaceID, "key", key))
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d: %s", w.Code, w.Body.String())
	}

	var remaining int
	if err := testPool.QueryRow(ctx,
		`SELECT count(*) FROM workspace_credential WHERE workspace_id = $1 AND key = $2`,
		testWorkspaceID, key).Scan(&remaining); err != nil {
		t.Fatalf("count remaining rows: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("credential still stored after delete: %d rows", remaining)
	}

	var deleted int
	if err := testPool.QueryRow(ctx, `
		SELECT count(*) FROM activity_log
		WHERE workspace_id = $1 AND action = 'workspace_credential_deleted' AND details->>'key' = $2
	`, testWorkspaceID, key).Scan(&deleted); err != nil {
		t.Fatalf("count delete audit rows: %v", err)
	}
	if deleted != 1 {
		t.Errorf("workspace_credential_deleted rows = %d; want 1", deleted)
	}

	// A second delete has nothing to remove and must say so rather than
	// writing an audit row for a credential that was never there.
	w = httptest.NewRecorder()
	testHandler.DeleteWorkspaceCredential(w, workspaceCredentialRequest(
		testUserID, http.MethodDelete,
		"/api/workspaces/"+testWorkspaceID+"/credentials/"+key, nil,
		"id", testWorkspaceID, "key", key))
	if w.Code != http.StatusNotFound {
		t.Fatalf("second delete: expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestWorkspaceCredentials_RejectsInvalidWrites(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()

	cases := []struct {
		name  string
		key   string
		value string
	}{
		{"key starts with a digit", "1BAD", "v"},
		{"key contains a dash", "BAD-KEY", "v"},
		{"key too long", strings.Repeat("A", maxWorkspaceCredentialKeyLength+1), "v"},
		{"empty value", workspaceCredentialTestPrefix + "EMPTY", ""},
		{"value too long", workspaceCredentialTestPrefix + "BIG", strings.Repeat("x", maxWorkspaceCredentialValueLength+1)},
		// The daemon drops these names when it layers env onto a child
		// process, so accepting one would look saved and never arrive.
		{"reserved MULTICA_ prefix", "MULTICA_API_TOKEN", "v"},
		{"reserved PATH", "PATH", "v"},
		{"reserved HOME", "HOME", "v"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cleanupWorkspaceCredentialKeys(t, tc.key)
			w := putWorkspaceCredential(t, testUserID, tc.key, tc.value)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			var stored int
			if err := testPool.QueryRow(ctx,
				`SELECT count(*) FROM workspace_credential WHERE workspace_id = $1 AND key = $2`,
				testWorkspaceID, tc.key).Scan(&stored); err != nil {
				t.Fatalf("count stored rows: %v", err)
			}
			if stored != 0 {
				t.Fatalf("a rejected write stored %d rows", stored)
			}
		})
	}
}

func TestWorkspaceCredentials_PlainMemberForbidden(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	const key = workspaceCredentialTestPrefix + "MEMBER_TARGET"
	cleanupWorkspaceCredentialKeys(t, key)
	if w := putWorkspaceCredential(t, testUserID, key, "owner-only-value"); w.Code != http.StatusOK {
		t.Fatalf("seed as owner: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	memberID := createPermissionTestMember(t, "wc-test-member@multica.test")

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		params []string
		fn     func(http.ResponseWriter, *http.Request)
	}{
		{"list", http.MethodGet, "/api/workspaces/" + testWorkspaceID + "/credentials", nil,
			[]string{"id", testWorkspaceID}, testHandler.ListWorkspaceCredentials},
		{"upsert", http.MethodPut, "/api/workspaces/" + testWorkspaceID + "/credentials/" + key,
			map[string]any{"value": "stolen"}, []string{"id", testWorkspaceID, "key", key},
			testHandler.UpsertWorkspaceCredential},
		{"reveal", http.MethodPost, "/api/workspaces/" + testWorkspaceID + "/credentials/" + key + "/reveal", nil,
			[]string{"id", testWorkspaceID, "key", key}, testHandler.RevealWorkspaceCredential},
		{"delete", http.MethodDelete, "/api/workspaces/" + testWorkspaceID + "/credentials/" + key, nil,
			[]string{"id", testWorkspaceID, "key", key}, testHandler.DeleteWorkspaceCredential},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.fn(w, workspaceCredentialRequest(memberID, tc.method, tc.path, tc.body, tc.params...))
			if w.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for a plain member, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

// An agent run must never read the credentials every other agent in the
// workspace runs with, not even when its backing human is the workspace owner.
func TestWorkspaceCredentials_AgentActorForbidden(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	const key = workspaceCredentialTestPrefix + "AGENT_TARGET"
	cleanupWorkspaceCredentialKeys(t, key)
	if w := putWorkspaceCredential(t, testUserID, key, "owner-only-value"); w.Code != http.StatusOK {
		t.Fatalf("seed as owner: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	hostAgentID := createHandlerTestAgent(t, "wc-actor-host-agent", nil)
	hostTaskID := createHandlerTestTaskForAgent(t, hostAgentID)

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		params []string
		fn     func(http.ResponseWriter, *http.Request)
	}{
		{"list", http.MethodGet, "/api/workspaces/" + testWorkspaceID + "/credentials", nil,
			[]string{"id", testWorkspaceID}, testHandler.ListWorkspaceCredentials},
		{"reveal", http.MethodPost, "/api/workspaces/" + testWorkspaceID + "/credentials/" + key + "/reveal", nil,
			[]string{"id", testWorkspaceID, "key", key}, testHandler.RevealWorkspaceCredential},
		{"upsert", http.MethodPut, "/api/workspaces/" + testWorkspaceID + "/credentials/" + key,
			map[string]any{"value": "exfiltrated"}, []string{"id", testWorkspaceID, "key", key},
			testHandler.UpsertWorkspaceCredential},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := workspaceCredentialRequest(testUserID, tc.method, tc.path, tc.body, tc.params...)
			req.Header.Set("X-Agent-ID", hostAgentID)
			req.Header.Set("X-Task-ID", hostTaskID)
			w := httptest.NewRecorder()
			tc.fn(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("expected 403 from an agent actor, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestWorkspaceCredentials_WorkspaceCap(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()

	t.Cleanup(func() {
		testPool.Exec(context.Background(),
			`DELETE FROM workspace_credential WHERE workspace_id = $1 AND key LIKE $2`,
			testWorkspaceID, workspaceCredentialTestPrefix+"CAP_%")
	})
	if _, err := testPool.Exec(ctx, `
		INSERT INTO workspace_credential (workspace_id, key, value)
		SELECT $1, $2 || g, 'v' FROM generate_series(1, $3) g
	`, testWorkspaceID, workspaceCredentialTestPrefix+"CAP_", maxWorkspaceCredentialsPerWorkspace); err != nil {
		t.Fatalf("seed the workspace cap: %v", err)
	}

	// Rotating an existing key stays allowed at the cap; only a new key is
	// refused, so an admin can still fix a wrong value.
	if w := putWorkspaceCredential(t, testUserID, workspaceCredentialTestPrefix+"CAP_1", "rotated"); w.Code != http.StatusOK {
		t.Fatalf("rotate at the cap: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	const overflowKey = workspaceCredentialTestPrefix + "CAP_OVERFLOW"
	cleanupWorkspaceCredentialKeys(t, overflowKey)
	w := putWorkspaceCredential(t, testUserID, overflowKey, "one-too-many")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("new key at the cap: expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// A key rotation must reach this table too: a value written before encryption
// is sealed by Encrypt and handed back by Decrypt, so retiring a key can never
// strand a workspace credential.
func TestWorkspaceCredentials_BackfillSealsAndRestores(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	codec := enableAgentSecretsForTest(t, 0x22)

	const key, secret = workspaceCredentialTestPrefix + "BACKFILL", "backfill-secret-0001"
	cleanupWorkspaceCredentialKeys(t, key)
	// A row as it looked before encryption: plaintext in place, nothing sealed.
	if _, err := testPool.Exec(ctx,
		`INSERT INTO workspace_credential (workspace_id, key, value) VALUES ($1, $2, $3)`,
		testWorkspaceID, key, secret); err != nil {
		t.Fatalf("seed a plaintext credential: %v", err)
	}
	t.Cleanup(func() {
		if _, err := agentsecret.Backfill(context.Background(), testHandler.Queries, codec, agentsecret.Decrypt, 50); err != nil {
			t.Errorf("cleanup decrypt: %v", err)
		}
	})

	read := func() (string, []byte) {
		t.Helper()
		var plain string
		var sealed []byte
		if err := testPool.QueryRow(ctx,
			`SELECT value, value_sealed FROM workspace_credential WHERE workspace_id = $1 AND key = $2`,
			testWorkspaceID, key).Scan(&plain, &sealed); err != nil {
			t.Fatalf("read stored credential: %v", err)
		}
		return plain, sealed
	}

	report, err := agentsecret.Backfill(ctx, testHandler.Queries, codec, agentsecret.Encrypt, 50)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if counts := report[agentsecret.FieldWorkspaceCredentialValue]; counts == nil || counts.Changed < 1 {
		t.Fatalf("encrypt report = %+v; want the credential table covered", report)
	}
	plain, sealed := read()
	if plain != "" || len(sealed) == 0 {
		t.Fatalf("after encrypt: value = %q, sealed = %d bytes; want placeholder and ciphertext", plain, len(sealed))
	}
	assertNoPlaintext(t, "sealed column", sealed, secret)

	// A second pass finds nothing left to seal.
	if again, err := agentsecret.Backfill(ctx, testHandler.Queries, codec, agentsecret.Encrypt, 50); err != nil {
		t.Fatalf("second encrypt: %v", err)
	} else if counts := again[agentsecret.FieldWorkspaceCredentialValue]; counts != nil && counts.Changed != 0 {
		t.Fatalf("second encrypt changed %d credential values", counts.Changed)
	}

	if _, err := agentsecret.Backfill(ctx, testHandler.Queries, codec, agentsecret.Decrypt, 50); err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if plain, sealed = read(); plain != secret || sealed != nil {
		t.Fatalf("after decrypt: value = %q, sealed = %d bytes; want the original plaintext", plain, len(sealed))
	}
}
