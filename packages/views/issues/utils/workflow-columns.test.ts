// @vitest-environment node
import { describe, expect, it, vi } from "vitest";
import type { IssueWorkflow } from "@multica/core/types";
import { useColumnWorkflow, workflowColumns } from "./workflow-columns";

const workflow: IssueWorkflow = {
  id: "wf-1",
  workspace_id: "ws-1",
  name: "Delivery",
  description: "",
  is_default: false,
  owner_id: null,
  steps: ["todo", "code_review", "in_progress", "done"].map((status_key) => ({
    status_key,
    handler: { type: "none" as const },
    instructions: "",
  })),
  project_ids: [],
  created_at: "",
  updated_at: "",
};

const reviewWorkflow: IssueWorkflow = {
  ...workflow,
  id: "wf-2",
  name: "Delivery with review",
  steps: ["todo", "coding", "in_review", "building", "blocked", "done"].map((status_key) => ({
    status_key,
    handler: { type: "none" as const },
    instructions: "",
  })),
};

const { defaultWithoutBlocked } = vi.hoisted(() => ({
  defaultWithoutBlocked: {
    id: "default",
    workspace_id: "ws-1",
    name: "Default",
    description: "",
    is_default: true,
    owner_id: null,
    steps: ["todo", "in_progress", "in_review", "done", "cancelled"].map((status_key) => ({
      status_key,
      handler: { type: "none" as const },
      instructions: "",
    })),
    project_ids: [],
    created_at: "",
    updated_at: "",
  },
}));

vi.mock("@multica/core/issue-workflows", () => ({
  defaultWorkflow: () => defaultWithoutBlocked,
  useIssueWorkflows: () => ({ workflows: [defaultWithoutBlocked] }),
  useProjectWorkflow: () => defaultWithoutBlocked,
}));

describe("workflowColumns (MUL-7420)", () => {
  it("passes catalog columns through for the Default workflow", () => {
    expect(workflowColumns(["backlog", "todo", "done"], null)).toEqual(["backlog", "todo", "done"]);
  });

  it("uses workflow order and drops statuses the workflow does not list", () => {
    expect(workflowColumns(["backlog", "todo", "in_progress", "done", "code_review"], workflow)).toEqual([
      "todo",
      "code_review",
      "in_progress",
      "done",
    ]);
  });

  it("keeps hidden columns hidden", () => {
    expect(workflowColumns(["todo", "done"], workflow)).toEqual(["todo", "done"]);
    expect(workflowColumns(null, workflow)).toEqual(["todo", "code_review", "in_progress", "done"]);
  });

  it("shows blocked directly behind in_review, wherever the workflow lists it", () => {
    expect(workflowColumns(null, reviewWorkflow)).toEqual([
      "todo",
      "coding",
      "in_review",
      "blocked",
      "building",
      "done",
    ]);
  });

  it("keeps blocked behind in_review after narrowing to visible columns", () => {
    expect(workflowColumns(["coding", "in_review", "blocked", "done"], reviewWorkflow)).toEqual([
      "coding",
      "in_review",
      "blocked",
      "done",
    ]);
  });

  it("keeps the workflow order when it lists no in_review column", () => {
    const withoutReview: IssueWorkflow = {
      ...reviewWorkflow,
      steps: ["todo", "coding", "blocked", "done"].map((status_key) => ({
        status_key,
        handler: { type: "none" as const },
        instructions: "",
      })),
    };
    expect(workflowColumns(null, withoutReview)).toEqual(["todo", "coding", "blocked", "done"]);
  });
});

describe("useColumnWorkflow (MUL-7420)", () => {
  it("follows Default outside a project without feature flag configuration", () => {
    expect(useColumnWorkflow("ws-1", null, false).workflow).toBe(defaultWithoutBlocked);
  });

  it("follows the project's workflow on a project board", () => {
    expect(useColumnWorkflow("ws-1", "project-1", false).workflow).toBe(defaultWithoutBlocked);
  });

  it("lets an explicit status filter reach a status the project's workflow dropped", () => {
    const { workflow: selected } = useColumnWorkflow("ws-1", "project-1", true);
    expect(workflowColumns(["blocked"], selected)).toEqual(["blocked"]);
  });
});
