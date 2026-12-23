import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import type { IssueWorkflow } from "@multica/core/types";
import type { MenuPrimitives } from "../../common/menu-primitives";
import { renderWithI18n } from "../../test/i18n";
import { StageAdvanceMenuItems, StageAdvanceSection } from "./stage-advance-section";

// One-click accept/reject lives or dies on a few promises the UI makes:
//   - it only appears on human steps of the issue's own workflow;
//   - a click writes exactly the workflow's next/back status (no manual drag);
//   - the success toast carries an Undo that reverts the status AND cancels
//     only the runs the move itself triggered — pre-existing tasks are never
//     touched, because killing an unrelated run is worse than not undoing.

const { fetchQuery, invalidateQueries, updateMock, cancelTaskMock, wfRef, tasksRef, toastCalls } = vi.hoisted(() => ({
  fetchQuery: vi.fn(),
  invalidateQueries: vi.fn(),
  updateMock: vi.fn(),
  cancelTaskMock: vi.fn(),
  wfRef: { current: null as unknown },
  tasksRef: { current: [] as { id: string; status: string; agent_id: string }[] },
  toastCalls: [] as { kind: string; message: string; opts?: { action?: { label: string; onClick: () => void } } }[],
}));

// The exported `api` is a proxy without a set trap, so stubbing the property
// on it would not stick; replace the module export instead.
vi.mock("@multica/core/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@multica/core/api")>();
  return { ...actual, api: { cancelTask: cancelTaskMock } };
});

vi.mock("@tanstack/react-query", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-query")>()),
  useQueryClient: () => ({ fetchQuery, invalidateQueries }),
  // The hook subscribes to the issue's task list to hold the buttons while a
  // run is going; feed it from a ref so each case controls the active state.
  useQuery: () => ({ data: tasksRef.current }),
}));

// Only the workflow lookup is faked; stageAdvanceTargets stays the real one so
// these tests fail if the view stops asking it the right question.
vi.mock("@multica/core/issue-workflows", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@multica/core/issue-workflows")>()),
  useProjectWithWorkflow: () => ({
    project: null,
    workflow: wfRef.current,
    defaultWorkflow: wfRef.current,
  }),
}));

vi.mock("@multica/core/issues/mutations", () => ({
  useUpdateIssue: () => ({ mutateAsync: updateMock, isPending: false }),
}));

vi.mock("@multica/core/hooks", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@multica/core/hooks")>()),
  useWorkspaceId: () => "ws-1",
}));

// Unknown custom statuses label as their raw key, which keeps toast
// assertions independent of the catalog.
vi.mock("@multica/core/issue-statuses/hooks", () => ({
  useIssueStatuses: () => ({
    categoryOf: (key: string) =>
      key === "done" ? "done" : key === "cancelled" ? "closed" : "in_progress",
    colorOf: () => "#888888",
    iconOf: () => "circle",
    entryOf: () => undefined,
  }),
}));

vi.mock("sonner", () => ({
  toast: {
    success: (m: string, o?: { action?: { label: string; onClick: () => void } }) =>
      toastCalls.push({ kind: "success", message: m, opts: o }),
    info: (m: string, o?: { action?: { label: string; onClick: () => void } }) =>
      toastCalls.push({ kind: "info", message: m, opts: o }),
    error: (m: string, o?: { action?: { label: string; onClick: () => void } }) =>
      toastCalls.push({ kind: "error", message: m, opts: o }),
  },
}));

const PIPELINE = {
  id: "wf-1",
  workspace_id: "ws-1",
  name: "pipeline",
  description: "",
  is_default: true,
  owner_id: null,
  steps: [
    { status_key: "todo", handler: { type: "none" }, instructions: "" },
    { status_key: "coding", handler: { type: "agent", id: "agent-code" }, instructions: "" },
    { status_key: "testing", handler: { type: "agent", id: "agent-code" }, instructions: "" },
    { status_key: "in_review", handler: { type: "none" }, instructions: "", back_status_key: "blocked" },
    { status_key: "building", handler: { type: "agent", id: "agent-build" }, instructions: "" },
    { status_key: "releasing", handler: { type: "none" }, instructions: "" },
    { status_key: "blocked", handler: { type: "none" }, instructions: "" },
    { status_key: "done", handler: { type: "none" }, instructions: "" },
    { status_key: "cancelled", handler: { type: "none" }, instructions: "" },
  ],
  project_ids: [],
  created_at: "",
  updated_at: "",
} as unknown as IssueWorkflow;

const ISSUE = { id: "i-1", status: "in_review", project_id: "p-1" };

function task(id: string, status: string, agentId = "agent-code") {
  return { id, status, agent_id: agentId };
}

const menuStub = {
  Item: ({
    children,
    onClick,
    disabled,
  }: {
    children: ReactNode;
    onClick?: () => void;
    disabled?: boolean;
  }) => (
    <button type="button" onClick={onClick} disabled={disabled}>
      {children}
    </button>
  ),
} as unknown as MenuPrimitives;

beforeEach(() => {
  fetchQuery.mockReset();
  invalidateQueries.mockReset();
  updateMock.mockReset();
  updateMock.mockResolvedValue(undefined);
  cancelTaskMock.mockReset();
  cancelTaskMock.mockResolvedValue(undefined);
  toastCalls.length = 0;
  wfRef.current = PIPELINE;
  tasksRef.current = [];
  // One pre-existing running task, present in both snapshots.
  fetchQuery.mockResolvedValue([task("t-old", "running")]);
});

describe("StageAdvanceSection", () => {
  it("offers accept and reject with their target statuses on a human step", () => {
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    expect(screen.getByRole("button", { name: /Stage advance/i })).toBeVisible();
    const accept = screen.getByRole("button", { name: /Accept/ });
    expect(accept).toHaveTextContent("building");
    const reject = screen.getByRole("button", { name: /Reject/ });
    expect(reject).toHaveTextContent("Blocked");
  });

  it("renders nothing on an agent step or without a workflow", () => {
    const { rerender } = renderWithI18n(<StageAdvanceSection issue={{ ...ISSUE, status: "coding" }} />);
    expect(screen.queryByText("Stage advance")).not.toBeInTheDocument();
    rerender(<StageAdvanceSection issue={ISSUE} />);
    wfRef.current = null;
    rerender(<StageAdvanceSection issue={ISSUE} />);
    expect(screen.queryByText("Stage advance")).not.toBeInTheDocument();
  });

  it("holds the buttons while an agent is still running", () => {
    tasksRef.current = [task("t-live", "running", "agent-code")];
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    expect(screen.getByRole("button", { name: /Accept/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: /Reject/ })).toBeDisabled();
    expect(updateMock).not.toHaveBeenCalled();
  });

  it("enables the buttons once no run is active", () => {
    tasksRef.current = [task("t-done", "completed", "agent-code")];
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    expect(screen.getByRole("button", { name: /Accept/ })).toBeEnabled();
    expect(screen.getByRole("button", { name: /Reject/ })).toBeEnabled();
  });

  it("accept writes the next status and the toast offers an undo", async () => {
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    fireEvent.click(screen.getByRole("button", { name: /Accept/ }));

    await waitFor(() =>
      expect(updateMock).toHaveBeenCalledWith({ id: "i-1", status: "building" }),
    );
    await waitFor(() => expect(toastCalls).toHaveLength(1));
    expect(toastCalls[0]!.kind).toBe("success");
    expect(toastCalls[0]!.message).toContain("building");
    expect(toastCalls[0]!.opts?.action?.label).toBe("Undo");
  });

  it("undo reverts the status and cancels only the run the move created", async () => {
    // Snapshot before the move: just t-old. After: t-old plus the handoff's t-new.
    fetchQuery
      .mockResolvedValueOnce([task("t-old", "running")])
      .mockResolvedValueOnce([task("t-old", "running"), task("t-new", "queued", "agent-build")]);
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    fireEvent.click(screen.getByRole("button", { name: /Accept/ }));
    await waitFor(() => expect(toastCalls).toHaveLength(1));

    toastCalls[0]!.opts!.action!.onClick();

    await waitFor(() =>
      expect(updateMock).toHaveBeenCalledWith({ id: "i-1", status: "in_review" }),
    );
    await waitFor(() => expect(cancelTaskMock).toHaveBeenCalledWith("i-1", "t-new"));
    expect(cancelTaskMock).not.toHaveBeenCalledWith("i-1", "t-old");
    expect(invalidateQueries).toHaveBeenCalled();
    await waitFor(() => expect(toastCalls).toHaveLength(2));
    expect(toastCalls[1]!.kind).toBe("success");
    expect(toastCalls[1]!.message).toContain("In Review");
  });

  it("warns instead of claiming a clean undo when a cancel fails", async () => {
    fetchQuery
      .mockResolvedValueOnce([task("t-old", "running")])
      .mockResolvedValueOnce([task("t-old", "running"), task("t-new", "queued", "agent-build")]);
    cancelTaskMock.mockRejectedValue(new Error("gone"));
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    fireEvent.click(screen.getByRole("button", { name: /Accept/ }));
    await waitFor(() => expect(toastCalls).toHaveLength(1));

    toastCalls[0]!.opts!.action!.onClick();

    await waitFor(() => expect(toastCalls).toHaveLength(2));
    expect(toastCalls[1]!.kind).toBe("info");
  });

  it("reject writes the step's back status", async () => {
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    fireEvent.click(screen.getByRole("button", { name: /Reject/ }));

    await waitFor(() =>
      expect(updateMock).toHaveBeenCalledWith({ id: "i-1", status: "blocked" }),
    );
    expect(toastCalls[0]?.message).toContain("Blocked");
  });

  it("toasts an error and skips the undo affordance when the move fails", async () => {
    updateMock.mockRejectedValue(new Error("network"));
    renderWithI18n(<StageAdvanceSection issue={ISSUE} />);
    fireEvent.click(screen.getByRole("button", { name: /Accept/ }));

    await waitFor(() => expect(toastCalls).toHaveLength(1));
    expect(toastCalls[0]!.kind).toBe("error");
    expect(toastCalls[0]!.opts?.action).toBeUndefined();
  });
});

describe("StageAdvanceMenuItems", () => {
  it("adds the two moves to the issue actions menu", async () => {
    renderWithI18n(<StageAdvanceMenuItems issue={ISSUE} primitives={menuStub} />);
    fireEvent.click(screen.getByRole("button", { name: /Accept · move to building/ }));

    await waitFor(() =>
      expect(updateMock).toHaveBeenCalledWith({ id: "i-1", status: "building" }),
    );
  });

  it("renders nothing on an agent step", () => {
    renderWithI18n(
      <StageAdvanceMenuItems issue={{ ...ISSUE, status: "coding" }} primitives={menuStub} />,
    );
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("disables the moves while an agent is running", () => {
    tasksRef.current = [task("t-live", "running", "agent-code")];
    renderWithI18n(<StageAdvanceMenuItems issue={ISSUE} primitives={menuStub} />);
    expect(screen.getByRole("button", { name: /Accept · move to building/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: /Reject · send back to Blocked/ })).toBeDisabled();
  });
});
