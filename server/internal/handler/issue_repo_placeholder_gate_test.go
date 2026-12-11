package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/issueworkflow"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/testutil"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// Project-repo placeholder gate: a handoff whose step or agent instructions
// name the project's git repository is never dispatched while the project
// resolves none — the status change still lands, and the issue carries a
// system notice explaining the missing run.

const gateTestRepoURL = "https://github.com/multica-ai/gate-repo"

func gateInstructions(branches bool) string {
	if branches {
		return "Clone {{repo_url}}, commit on {{work_branch}}, MR into {{base_branch}}."
	}
	return "Clone {{repo_url}} and open a merge request."
}

// gateRepoAgent is a ready agent (the shared test runtime) whose own
// instructions name the project repo.
func gateRepoAgent(t *testing.T, name, instructions string) string {
	t.Helper()
	return dbfx.Agent(t, name, handlerTestRuntimeID(t), testutil.Cols{
		"instructions": instructions,
		"custom_env":   testutil.Raw("'{}'::jsonb"),
		"custom_args":  testutil.Raw("'[]'::jsonb"),
	})
}

func gateRepoRef(branches bool) map[string]any {
	ref := map[string]any{"url": gateTestRepoURL}
	if branches {
		ref["work_branch"] = "portal_multica"
		ref["base_branch"] = "portal_gray"
	}
	return ref
}

func attachGateRepo(t *testing.T, projectID string, ref map[string]any) {
	t.Helper()
	dbfx.Insert(t, "project_resource", testutil.Cols{
		"project_id":    projectID,
		"workspace_id":  testWorkspaceID,
		"resource_type": "github_repo",
		"resource_ref":  string(mustJSON(t, ref)),
		"position":      0,
	})
}

func gateQueuedRuns(t *testing.T, issueID, agentID string) int {
	t.Helper()
	var n int
	dbfx.QueryRow(t, `SELECT count(*) FROM agent_task_queue WHERE issue_id = $1 AND agent_id = $2`, issueID, agentID).Scan(&n)
	return n
}

func gateRepoNotices(t *testing.T, issueID string) int {
	t.Helper()
	var n int
	dbfx.QueryRow(t, `SELECT count(*) FROM comment
		WHERE issue_id = $1 AND author_type = 'system' AND content = $2`,
		issueID, service.ProjectRepoMissingNotice).Scan(&n)
	return n
}

func TestHandoffWithUnresolvedRepoPlaceholdersDeclinesRun(t *testing.T) {
	seedTestCatalog(t)
	agentID := gateRepoAgent(t, "repo-gate-status", "")
	projectID := createWorkflowTestProject(t, "Repo gate status project")
	setColumnHandoff(t, projectID, "in_progress", handToAgent(agentID, gateInstructions(false))).Want(http.StatusOK)
	issueID := dbfx.Issue(t, "gate status handoff", testutil.Cols{
		"project_id": projectID, "status": "todo", "number": 93101,
	})

	// Entering the column without a project repo: the move lands, no run starts.
	updateIssueForTest(t, issueID, map[string]any{"status": "in_progress"}).Want(http.StatusOK)
	if status, at, _ := issueStatusAndAssignee(t, issueID); status != "in_progress" || at != "agent" {
		t.Fatalf("issue after the move = (%s, %s), want the handoff to land", status, at)
	}
	if n := gateQueuedRuns(t, issueID, agentID); n != 0 {
		t.Fatalf("queued runs with no project repo = %d, want none", n)
	}
	if n := gateRepoNotices(t, issueID); n != 1 {
		t.Fatalf("system notices = %d, want one", n)
	}

	// Attach the repo the placeholders name; the re-entry dispatches.
	attachGateRepo(t, projectID, gateRepoRef(false))
	updateIssueForTest(t, issueID, map[string]any{"status": "todo"}).Want(http.StatusOK)
	updateIssueForTest(t, issueID, map[string]any{"status": "in_progress"}).Want(http.StatusOK)
	if n := gateQueuedRuns(t, issueID, agentID); n != 1 {
		t.Fatalf("queued runs after attaching the repo = %d, want one", n)
	}

	// The claim brief resolves the placeholder — the agent never reads
	// {{repo_url}} verbatim. The brief is only rendered for the step's own
	// assignee, so the task must name the handler agent.
	flow := testHandler.claimProjectWorkflow(context.Background(),
		getIssueForWorkflowTest(t, issueID), &db.AgentTaskQueue{AgentID: parseUUID(agentID)}, false, false)
	if flow == nil {
		t.Fatal("claim carries no workflow brief")
	}
	if !strings.Contains(flow.Brief, gateTestRepoURL) || strings.Contains(flow.Brief, issueworkflow.PlaceholderRepoURL) {
		t.Fatalf("brief does not resolve the repo:\n%s", flow.Brief)
	}
}

func TestHandoffPlaceholdersNeedEveryNamedBranch(t *testing.T) {
	seedTestCatalog(t)
	agentID := gateRepoAgent(t, "repo-gate-branch", "")
	projectID := createWorkflowTestProject(t, "Repo gate branch project")
	setColumnHandoff(t, projectID, "in_progress", handToAgent(agentID, gateInstructions(true))).Want(http.StatusOK)
	issueID := dbfx.Issue(t, "gate branch handoff", testutil.Cols{
		"project_id": projectID, "status": "todo", "number": 93102,
	})

	// A repo without the branches the step names is still unresolved.
	attachGateRepo(t, projectID, gateRepoRef(false))
	updateIssueForTest(t, issueID, map[string]any{"status": "in_progress"}).Want(http.StatusOK)
	if n := gateQueuedRuns(t, issueID, agentID); n != 0 {
		t.Fatalf("queued runs with a branch-less repo = %d, want none", n)
	}
	if n := gateRepoNotices(t, issueID); n != 1 {
		t.Fatalf("system notices = %d, want one", n)
	}

	// Replace the ref with one carrying both branches; the re-entry dispatches.
	dbfx.Exec(t, `UPDATE project_resource SET resource_ref = $2::jsonb
		WHERE project_id = $1 AND resource_type = 'github_repo'`, projectID, mustJSON(t, gateRepoRef(true)))
	updateIssueForTest(t, issueID, map[string]any{"status": "todo"}).Want(http.StatusOK)
	updateIssueForTest(t, issueID, map[string]any{"status": "in_progress"}).Want(http.StatusOK)
	if n := gateQueuedRuns(t, issueID, agentID); n != 1 {
		t.Fatalf("queued runs after the branches landed = %d, want one", n)
	}
}

func TestCreateWithUnresolvedRepoPlaceholdersDeclinesRun(t *testing.T) {
	seedTestCatalog(t)
	// The gate reads the running agent's own instructions too: here only the
	// agent (not the step) names the repo.
	agentID := gateRepoAgent(t, "repo-gate-create", gateInstructions(false))
	projectID := createWorkflowTestProject(t, "Repo gate create project")
	setColumnHandoff(t, projectID, "in_progress", handToAgent(agentID, "Implement it.")).Want(http.StatusOK)

	var created IssueResponse
	testutil.Call(t, testHandler.CreateIssue, newRequest("POST", "/api/issues?workspace_id="+testWorkspaceID, map[string]any{
		"title": "gate create", "status": "in_progress", "project_id": projectID,
	})).Want(http.StatusCreated).JSON(&created)
	if n := gateQueuedRuns(t, created.ID, agentID); n != 0 {
		t.Fatalf("queued runs for a repo-less create = %d, want none", n)
	}
	if n := gateRepoNotices(t, created.ID); n != 1 {
		t.Fatalf("system notices = %d, want one", n)
	}
}

func getIssueForWorkflowTest(t *testing.T, issueID string) db.Issue {
	t.Helper()
	issue, err := testHandler.Queries.GetIssue(context.Background(), parseUUID(issueID))
	if err != nil {
		t.Fatalf("load issue %s: %v", issueID, err)
	}
	return issue
}

// One git repository per project: the second attachment is refused on both
// write surfaces, and work/base branches survive validation.
func TestProjectAttachesAtMostOneGithubRepo(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	var project ProjectResponse
	testutil.Call(t, testHandler.CreateProject, newRequest("POST", "/api/projects?workspace_id="+testWorkspaceID, map[string]any{
		"title": fmt.Sprintf("Single repo project %d", time.Now().UnixNano()),
	})).Want(http.StatusCreated).JSON(&project)
	t.Cleanup(func() {
		ctx := context.Background()
		testPool.Exec(ctx, `DELETE FROM project_resource WHERE project_id = $1`, project.ID)
		testPool.Exec(ctx, `DELETE FROM project WHERE id = $1`, project.ID)
	})

	first := map[string]any{
		"resource_type": "github_repo",
		"resource_ref":  gateRepoRef(true),
	}
	var created ProjectResourceResponse
	testutil.Call(t, testHandler.CreateProjectResource,
		withURLParam(newRequest("POST", "/api/projects/"+project.ID+"/resources", first), "id", project.ID),
	).Want(http.StatusCreated).JSON(&created)
	var ref githubRepoRef
	if err := json.Unmarshal(created.ResourceRef, &ref); err != nil {
		t.Fatalf("decode ref: %v", err)
	}
	if ref.WorkBranch != "portal_multica" || ref.BaseBranch != "portal_gray" {
		t.Fatalf("branches not persisted: %+v", ref)
	}

	second := map[string]any{
		"resource_type": "github_repo",
		"resource_ref":  map[string]any{"url": "https://github.com/multica-ai/other-repo"},
	}
	testutil.Call(t, testHandler.CreateProjectResource,
		withURLParam(newRequest("POST", "/api/projects/"+project.ID+"/resources", second), "id", project.ID),
	).Want(http.StatusConflict)

	// The bundled-create surface refuses the same shape.
	testutil.Call(t, testHandler.CreateProject, newRequest("POST", "/api/projects?workspace_id="+testWorkspaceID, map[string]any{
		"title": fmt.Sprintf("Two repos %d", time.Now().UnixNano()),
		"resources": []map[string]any{
			{"resource_type": "github_repo", "resource_ref": map[string]any{"url": "https://github.com/multica-ai/one"}},
			{"resource_type": "github_repo", "resource_ref": map[string]any{"url": "https://github.com/multica-ai/two"}},
		},
	})).Want(http.StatusBadRequest)

	// A local_directory alongside the single repo stays allowed.
	testutil.Call(t, testHandler.CreateProjectResource,
		withURLParam(newRequest("POST", "/api/projects/"+project.ID+"/resources", map[string]any{
			"resource_type": "local_directory",
			"resource_ref":  map[string]any{"daemon_id": "gate-daemon", "local_path": "/tmp/gate-dir", "execution_mode": "in_place"},
		}), "id", project.ID),
	).Want(http.StatusCreated)
}
