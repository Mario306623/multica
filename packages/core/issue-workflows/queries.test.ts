// @vitest-environment node
import { describe, expect, it } from "vitest";
import type { IssueWorkflow, IssueWorkflowStep } from "../types";
import {
  issueStatusWorkflow,
  projectMoveMayHandOff,
  resolveProjectWorkflow,
  sharedWorkflowStatusKeys,
  stageAdvanceTargets,
  stepHandsOff,
  statusAcceptsHandoff,
  workflowAllowsStatus,
  workflowBackStatus,
  workflowMiddleKeys,
  workflowNextStatus,
  workflowStep,
} from "./queries";

const manual = (status_key: string): IssueWorkflowStep => ({ status_key, handler: { type: "none" }, instructions: "" });

const columns = (...middle: string[]) =>
  ["backlog", "todo", ...middle, "blocked", "done", "cancelled"].map(manual);

const defaultWorkflow: IssueWorkflow = {
  id: "wf-default",
  workspace_id: "ws-1",
  name: "Default",
  description: "",
  is_default: true,
  owner_id: null,
  steps: columns("in_progress", "in_review"),
  project_ids: [],
  created_at: "",
  updated_at: "",
};

const content: IssueWorkflow = {
  ...defaultWorkflow,
  id: "wf-content",
  name: "Content",
  is_default: false,
  owner_id: null,
  steps: columns("drafting", "editing"),
};

const lead: IssueWorkflowStep = { status_key: "in_review", handler: { type: "project_lead" }, instructions: "Review it." };

describe("project workflow resolution (MUL-7420)", () => {
  it("uses the project's workflow, else Default", () => {
    expect(resolveProjectWorkflow([defaultWorkflow, content], { workflow_id: "wf-content" })?.id).toBe("wf-content");
    expect(resolveProjectWorkflow([defaultWorkflow, content], { workflow_id: null })?.id).toBe("wf-default");
    // A dangling reference renders as Default, like the server treats it.
    expect(resolveProjectWorkflow([defaultWorkflow, content], { workflow_id: "gone" })?.id).toBe("wf-default");
  });

  it("is unknown while workflows load or without a project", () => {
    expect(resolveProjectWorkflow(undefined, { workflow_id: null })).toBeNull();
    expect(resolveProjectWorkflow([defaultWorkflow], undefined)).toBeNull();
    expect(resolveProjectWorkflow([], { workflow_id: null })).toBeNull();
  });

  it("carries the workflow's own handoffs", () => {
    const reviewed = { ...content, steps: content.steps.map((s) => (s.status_key === "editing" ? { ...lead, status_key: "editing" } : s)) };
    const resolved = resolveProjectWorkflow([defaultWorkflow, reviewed], { workflow_id: "wf-content" });
    expect(stepHandsOff(workflowStep(resolved, "editing"))).toBe(true);
    expect(workflowStep(resolved, "editing")?.instructions).toBe("Review it.");
    expect(stepHandsOff(workflowStep(resolved, "drafting"))).toBe(false);
  });
});

describe("issue status workflow (MUL-8250)", () => {
  const projects = [
    { id: "p-content", workflow_id: "wf-content" },
    { id: "p-default", workflow_id: null },
  ];

  it("uses Default outside a project and the project's workflow inside one", () => {
    const workflows = [defaultWorkflow, content];
    expect(issueStatusWorkflow(workflows, projects, { project_id: null })?.id).toBe("wf-default");
    expect(issueStatusWorkflow(workflows, projects, { project_id: "p-content" })?.id).toBe("wf-content");
    expect(issueStatusWorkflow(workflows, projects, { project_id: "p-default" })?.id).toBe("wf-default");
    expect(issueStatusWorkflow(workflows, undefined, { project_id: "p-content" })).toBeNull();
    expect(issueStatusWorkflow(undefined, projects, { project_id: null })).toBeNull();
  });

  it("limits a batch to the statuses every issue's workflow lists, Default included", () => {
    const workflows = [defaultWorkflow, content];
    const outside = sharedWorkflowStatusKeys(workflows, projects, [{ project_id: null }]);
    expect(outside && [...outside]).toEqual(["backlog", "todo", "in_progress", "in_review", "blocked", "done", "cancelled"]);
    const mixed = sharedWorkflowStatusKeys(workflows, projects, [{ project_id: null }, { project_id: "p-content" }]);
    expect(mixed && [...mixed]).toEqual(["backlog", "todo", "blocked", "done", "cancelled"]);
    expect(sharedWorkflowStatusKeys(undefined, projects, [{ project_id: null }])).toBeNull();
  });
});

describe("workflow helpers (MUL-7420)", () => {
  it("allows only the statuses a workflow lists, Default included", () => {
    expect(workflowAllowsStatus(null, "drafting")).toBe(true);
    expect(workflowAllowsStatus(defaultWorkflow, "drafting")).toBe(false);
    expect(workflowAllowsStatus(defaultWorkflow, "in_review")).toBe(true);
    expect(workflowAllowsStatus(content, "drafting")).toBe(true);
    expect(workflowAllowsStatus(content, "in_progress")).toBe(false);
  });

  it("names the middle columns and who may hand off", () => {
    expect(workflowMiddleKeys(content)).toEqual(["drafting", "editing"]);
    expect(statusAcceptsHandoff("todo")).toBe(true);
    expect(statusAcceptsHandoff("blocked")).toBe(true);
    expect(statusAcceptsHandoff("backlog")).toBe(false);
    expect(statusAcceptsHandoff("done")).toBe(false);
  });

  it("points a step at the next column unless it names its own", () => {
    expect(workflowNextStatus(content, "drafting")).toBe("editing");
    // blocked is a detour, not the next step.
    expect(workflowNextStatus(content, "editing")).toBe("done");
    const own = { ...content, steps: content.steps.map((s) => (s.status_key === "drafting" ? { ...s, next_status_key: "done" } : s)) };
    expect(workflowNextStatus(own, "drafting")).toBe("done");
    expect(workflowNextStatus(content, "cancelled")).toBe("");
    expect(workflowNextStatus(content, "missing")).toBe("");
  });

  it("matches the agent's brief for custom done and closed columns", () => {
    const withWontFix = { ...content, steps: columns("drafting", "editing", "wont_fix") };
    const categoryOf = (key: string) => (key === "wont_fix" || key === "cancelled" ? "closed" : key === "done" ? "done" : "started");
    // Finished work never goes to a closed column…
    expect(workflowNextStatus(withWontFix, "editing", categoryOf)).toBe("done");
    // …and a closed column routes only where its author chose.
    expect(workflowNextStatus(withWontFix, "wont_fix", categoryOf)).toBe("");
    const own = { ...withWontFix, steps: withWontFix.steps.map((s) => (s.status_key === "wont_fix" ? { ...s, next_status_key: "done" } : s)) };
    expect(workflowNextStatus(own, "wont_fix", categoryOf)).toBe("done");
    // Without a catalog the board order alone decides, as before.
    expect(workflowNextStatus(withWontFix, "editing")).toBe("wont_fix");
  });
});

describe("projectMoveMayHandOff", () => {
  const handsOffDrafting: IssueWorkflow = {
    ...content,
    steps: content.steps.map((s) => (s.status_key === "drafting" ? { ...s, handler: { type: "agent", id: "a-1" } } : s)),
  };

  it("checks the column the issue keeps", () => {
    expect(projectMoveMayHandOff(handsOffDrafting, "drafting")).toBe(true);
    expect(projectMoveMayHandOff(handsOffDrafting, "todo")).toBe(false);
  });

  it("asks the server when the issue lands on another column", () => {
    expect(projectMoveMayHandOff(handsOffDrafting, "in_progress")).toBe(true);
    expect(projectMoveMayHandOff(content, "in_progress")).toBe(false);
  });

  it("never asks without a workflow", () => {
    expect(projectMoveMayHandOff(null, "todo")).toBe(false);
  });

  it("keeps the issue's status on a move into Default, listed or not", () => {
    const reviewing = { ...defaultWorkflow, steps: defaultWorkflow.steps.map((s) => (s.status_key === "in_review" ? lead : s)) };
    expect(projectMoveMayHandOff(reviewing, "drafting")).toBe(false);
    expect(projectMoveMayHandOff(reviewing, "in_review")).toBe(true);
  });
});

describe("stage advance (one-click accept/reject)", () => {
  // A delivery pipeline shaped like the req2release workflow: agent columns
  // for the automated steps, human columns for review and sign-off, and
  // in_review sending rejected work to blocked rather than upstream.
  const steps: IssueWorkflowStep[] = [
    manual("todo"),
    { status_key: "coding", handler: { type: "agent", id: "a-coder" }, instructions: "" },
    { status_key: "testing", handler: { type: "agent", id: "a-tester" }, instructions: "" },
    { status_key: "merging", handler: { type: "agent", id: "a-merger" }, instructions: "" },
    { status_key: "in_review", handler: { type: "none" }, instructions: "", back_status_key: "blocked" },
    { status_key: "building", handler: { type: "agent", id: "a-deployer" }, instructions: "" },
    manual("releasing"),
    manual("blocked"),
    manual("done"),
    manual("cancelled"),
  ];
  const pipeline: IssueWorkflow = { ...content, id: "wf-pipeline", name: "Delivery", is_default: false, steps };

  it("walks back to the previous column unless the step names its own", () => {
    expect(workflowBackStatus(pipeline, "building")).toBe("in_review");
    expect(workflowBackStatus(pipeline, "in_review")).toBe("blocked");
    // blocked is a detour, never the fallback target.
    expect(workflowBackStatus({ steps: [manual("a"), manual("blocked"), manual("b")] }, "b")).toBe("a");
    expect(workflowBackStatus(pipeline, "todo")).toBe("");
    expect(workflowBackStatus(pipeline, "missing")).toBe("");
  });

  it("offers moves only on human columns inside the flow", () => {
    expect(stageAdvanceTargets(pipeline, "in_review")).toEqual({ accept: "building", reject: "blocked" });
    expect(stageAdvanceTargets(pipeline, "releasing")).toEqual({ accept: "done", reject: "building" });
    // Accepting on todo starts the first working step; there is nothing before it.
    expect(stageAdvanceTargets(pipeline, "todo")).toEqual({ accept: "coding", reject: "" });
    // Agent-owned, parking and closed columns offer nothing.
    expect(stageAdvanceTargets(pipeline, "coding")).toEqual({ accept: "", reject: "" });
    expect(stageAdvanceTargets(pipeline, "blocked")).toEqual({ accept: "", reject: "" });
    expect(stageAdvanceTargets(pipeline, "backlog")).toEqual({ accept: "", reject: "" });
    expect(stageAdvanceTargets(pipeline, "done")).toEqual({ accept: "", reject: "" });
    // A status the workflow no longer lists offers nothing either.
    expect(stageAdvanceTargets(pipeline, "drafting")).toEqual({ accept: "", reject: "" });
    expect(stageAdvanceTargets(null, "in_review")).toEqual({ accept: "", reject: "" });
  });

  it("respects a done-category custom column and its explicit route", () => {
    const categoryOf = (key: string) => (key === "shipped" || key === "done" ? "done" : key === "cancelled" ? "closed" : "started");
    const shipped = { ...pipeline, steps: [...steps.slice(0, 3), { ...manual("shipped") }, ...steps.slice(3)] };
    // work ends at the done column, not the next board column;
    // that is what an accept on the human step before it would follow.
    expect(workflowNextStatus(shipped, "testing", categoryOf)).toBe("shipped");
    // The done column itself offers no stage moves.
    expect(stageAdvanceTargets(shipped, "shipped", categoryOf)).toEqual({ accept: "", reject: "" });
    // …unless its author routed it on (what the accept of an earlier human
    // step would follow); the column itself still gets no stage buttons.
    const routed = { ...shipped, steps: shipped.steps.map((s) => (s.status_key === "shipped" ? { ...s, next_status_key: "in_review" } : s)) };
    expect(workflowNextStatus(routed, "shipped", categoryOf)).toBe("in_review");
    expect(stageAdvanceTargets(routed, "shipped", categoryOf)).toEqual({ accept: "", reject: "" });
  });
});
