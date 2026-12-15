import { defaultWorkflow, useIssueWorkflows, useProjectWorkflow } from "@multica/core/issue-workflows";
import type { IssueStatus, IssueWorkflow } from "@multica/core/types";

/**
 * The status columns of a surface whose columns follow a workflow (MUL-7420):
 * the workflow's steps, in workflow order, narrowed to `visible` (hidden-column
 * preferences and status filters). Without a workflow the catalog-ordered
 * `visible` list passes through unchanged. `visible === null` returns every
 * step.
 *
 * Board order is workflow order plus one display rule: `blocked` sits directly
 * behind `in_review`. The server pins `blocked` to the tail of every workflow,
 * so a board cannot place it next to the review column any other way.
 */
export function workflowColumns(
  visible: readonly IssueStatus[] | null,
  workflow: IssueWorkflow | null,
): IssueStatus[] {
  if (!workflow) return visible ? [...visible] : [];
  const keys = blockedBehindReview(workflow.steps.map((s) => s.status_key as IssueStatus));
  if (!visible) return keys;
  const allowed = new Set(visible);
  return keys.filter((key) => allowed.has(key));
}

/**
 * Moves `blocked` directly behind `in_review` and leaves every other column
 * where the workflow put it. A workflow that lists neither status, or only one
 * of them, keeps its own order.
 */
function blockedBehindReview(keys: IssueStatus[]): IssueStatus[] {
  const rest = keys.filter((key) => key !== "blocked");
  if (rest.length === keys.length) return keys;
  const review = rest.indexOf("in_review");
  if (review < 0) return keys;
  return [...rest.slice(0, review + 1), "blocked", ...rest.slice(review + 1)];
}

/**
 * The workflow a surface's columns follow (MUL-7420). A project surface shows
 * its project's columns. Elsewhere, columns follow Default.
 * A status outside the workflow is never a column; a status filter
 * that picks keys explicitly shows exactly those — on a project too, which is
 * how an issue left in a status its workflow no longer lists is found.
 */
export function useColumnWorkflow(
  wsId: string,
  projectId: string | null | undefined,
  hasStatusFilter: boolean,
): { workflow: IssueWorkflow | null } {
  const { workflows } = useIssueWorkflows(wsId);
  const projectWorkflow = useProjectWorkflow(wsId, projectId);
  if (hasStatusFilter) return { workflow: null };
  if (projectId) return { workflow: projectWorkflow };
  return { workflow: defaultWorkflow(workflows) };
}
