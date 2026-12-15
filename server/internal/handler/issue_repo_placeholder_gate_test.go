package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

// gateRepoNotices counts the refusals left on the issue for one gap shape in
// one language, so a test pins WHICH fix the notice asks for — attaching a
// repository or filling in the branch fields — and WHO it was written for.
// projectID is the issue's project, the panel the notice's shortcut opens.
func gateRepoNotices(t *testing.T, issueID string, gap *service.RepoPlaceholderGap, locale, projectID string) int {
	t.Helper()
	var n int
	dbfx.QueryRow(t, `SELECT count(*) FROM comment
		WHERE issue_id = $1 AND author_type = 'system' AND content = $2`,
		issueID, service.ProjectRepoMissingNotice(gap, locale, projectID)).Scan(&n)
	return n
}

// noRepoGap is the gap for text naming the repository while the project has
// none attached.
func noRepoGap() *service.RepoPlaceholderGap {
	return &service.RepoPlaceholderGap{Missing: []string{issueworkflow.PlaceholderRepoURL}}
}

// branchlessRepoGap is the gap for text naming both branches while the
// project's repository carries neither.
func branchlessRepoGap() *service.RepoPlaceholderGap {
	return &service.RepoPlaceholderGap{
		HasRepo: true,
		Missing: []string{issueworkflow.PlaceholderWorkBranch, issueworkflow.PlaceholderBaseBranch},
	}
}

// gateSystemNotices lists every refusal left on the issue, so a failing
// language assertion shows what was written instead.
func gateSystemNotices(t *testing.T, issueID string) []string {
	t.Helper()
	rows, err := testPool.Query(context.Background(),
		`SELECT content FROM comment WHERE issue_id = $1 AND author_type = 'system'`, issueID)
	if err != nil {
		t.Fatalf("read system notices: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			t.Fatalf("scan system notice: %v", err)
		}
		out = append(out, content)
	}
	return out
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
	if n := gateRepoNotices(t, issueID, noRepoGap(), "", projectID); n != 1 {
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
	if n := gateRepoNotices(t, issueID, branchlessRepoGap(), "", projectID); n != 1 {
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
	if n := gateRepoNotices(t, created.ID, noRepoGap(), "", projectID); n != 1 {
		t.Fatalf("system notices = %d, want one", n)
	}
}

// A comment is the one way to start a run that never passes through
// WillEnqueueRun, so it carries the same gate: an assignee whose instructions
// name branches the project's repository lacks starts nothing, and the refusal
// lands on the issue instead of the comment being answered by silence.
func TestCommentTriggerWithUnresolvedRepoPlaceholdersDeclinesRun(t *testing.T) {
	seedTestCatalog(t)
	agentID := gateRepoAgent(t, "repo-gate-comment", gateInstructions(true))
	projectID := createWorkflowTestProject(t, "Repo gate comment project")
	attachGateRepo(t, projectID, gateRepoRef(false))
	issueID := dbfx.Issue(t, "gate comment trigger", testutil.Cols{
		"project_id": projectID, "status": "todo", "number": 93103,
		"assignee_type": "agent", "assignee_id": agentID,
	})

	commentOn(t, issueID, "Please go ahead.", "", "")

	if n := gateQueuedRuns(t, issueID, agentID); n != 0 {
		t.Fatalf("queued runs for a branch-less repo = %d, want none", n)
	}
	if n := gateRepoNotices(t, issueID, branchlessRepoGap(), "", projectID); n != 1 {
		t.Fatalf("system notices = %d, want one", n)
	}
}

// The refusal is the only place the missing run is explained, so it follows
// the reader: a member whose profile language is Simplified Chinese gets the
// notice in Chinese, not the server default. The issue's creator keeps the
// fixture's unset language, so the triggering member's profile is what the
// notice has to pick up.
func TestRepoGateNoticeFollowsTheTriggeringMemberLanguage(t *testing.T) {
	seedTestCatalog(t)
	readerID := dbfx.User(t, "Chinese reader",
		fmt.Sprintf("gate-zh-%d@multica.ai", time.Now().UnixNano()),
		testutil.Cols{"language": "zh-Hans"})
	dbfx.Member(t, testWorkspaceID, readerID, "member")
	// The reader owns the agent: a private agent would refuse the comment
	// before the repo gate is ever reached.
	agentID := dbfx.Agent(t, "repo-gate-locale", handlerTestRuntimeID(t), testutil.Cols{
		"instructions": gateInstructions(true),
		"custom_env":   testutil.Raw("'{}'::jsonb"),
		"custom_args":  testutil.Raw("'[]'::jsonb"),
		"owner_id":     readerID,
	})
	projectID := createWorkflowTestProject(t, "Repo gate locale project")
	attachGateRepo(t, projectID, gateRepoRef(false))
	issueID := dbfx.Issue(t, "gate locale trigger", testutil.Cols{
		"project_id": projectID, "status": "todo", "number": 93104,
		"assignee_type": "agent", "assignee_id": agentID,
	})

	w := httptest.NewRecorder()
	req := withURLParam(newRequest("POST", "/api/issues/"+issueID+"/comments",
		map[string]any{"content": "Please go ahead."}), "id", issueID)
	req.Header.Set("X-User-ID", readerID)
	testHandler.CreateComment(w, req)
	if w.Code != http.StatusCreated && w.Code != http.StatusOK {
		t.Fatalf("comment: %d %s", w.Code, w.Body.String())
	}

	if n := gateQueuedRuns(t, issueID, agentID); n != 0 {
		t.Fatalf("queued runs for a branch-less repo = %d, want none", n)
	}
	if n := gateRepoNotices(t, issueID, branchlessRepoGap(), "zh-Hans", projectID); n != 1 {
		t.Fatalf("Chinese system notices = %d, want one; got %q", n, gateSystemNotices(t, issueID))
	}
	if n := gateRepoNotices(t, issueID, branchlessRepoGap(), "", projectID); n != 0 {
		t.Fatalf("English system notices = %d, want none", n)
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
