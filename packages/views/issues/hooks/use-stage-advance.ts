"use client";

import { useCallback, useMemo } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { api } from "@multica/core/api";
import { useWorkspaceId } from "@multica/core/hooks";
import { useIssueStatuses } from "@multica/core/issue-statuses/hooks";
import { stageAdvanceTargets, useProjectWithWorkflow } from "@multica/core/issue-workflows";
import { issueKeys, issueTasksOptions } from "@multica/core/issues/queries";
import { useUpdateIssue } from "@multica/core/issues/mutations";
import type { AgentTask, Issue } from "@multica/core/types";
import { useT } from "../../i18n";
import { useStatusLabel } from "../utils/status-label";

// One-click stage advance (accept / reject) for issues parked on a human
// workflow step.
//
// The targets come from the issue's own workflow — the step's next/back
// routes, else its neighbours in column order — so the person confirming a
// step never has to remember what the next column is called. The move is a
// plain status write: entering an agent-handled column hands off and starts
// the run server-side, exactly like dragging the card.
//
// The click is deliberately unconfirmed: the undo toast is the safety net.
// Undo moves the status back AND cancels the runs that the move itself
// triggered (found by diffing the issue's task ids captured before the move),
// so an accidental accept does not leave an agent working on a stale state.

/** Non-terminal task states, i.e. a run a stage move may still stop. */
const ACTIVE_TASK_STATUSES: readonly AgentTask["status"][] = [
  "queued",
  "dispatched",
  "waiting_local_directory",
  "deferred",
  "running",
];

export function useStageAdvance(issue: Pick<Issue, "id" | "status" | "project_id">) {
  const { t } = useT("issues");
  const wsId = useWorkspaceId();
  const qc = useQueryClient();
  const labelOf = useStatusLabel(wsId);
  const { categoryOf } = useIssueStatuses(wsId);
  const { workflow } = useProjectWithWorkflow(wsId, issue.project_id);
  const updateIssue = useUpdateIssue();

  const targets = useMemo(
    () => stageAdvanceTargets(workflow, issue.status, categoryOf),
    [workflow, issue.status, categoryOf],
  );
  const hasTargets = !!(targets.accept || targets.reject);

  // While a run is still going, advancing would either cancel it out from
  // under the agent or land the issue on the next step before the current
  // work is done. The same cached task list the section/menu already warms
  // tells us when to hold the buttons; task events keep it live.
  const { data: tasks } = useQuery({ ...issueTasksOptions(issue.id), enabled: hasTargets });
  const agentRunning = useMemo(
    () => !!tasks?.some((task) => ACTIVE_TASK_STATUSES.includes(task.status)),
    [tasks],
  );

  const advance = useCallback(
    async (direction: "accept" | "reject") => {
      const target = direction === "accept" ? targets.accept : targets.reject;
      if (!target || updateIssue.isPending || agentRunning) return;
      const from = issue.status;

      // Snapshot task ids BEFORE the write: the handoff creates its runs after
      // this point, so the undo can tell a run this move triggered from one
      // that already existed. A failed snapshot degrades to cancelling only
      // active runs of the column being left, never "everything active".
      let known: Set<string> | null = null;
      try {
        const tasks = await qc.fetchQuery(issueTasksOptions(issue.id));
        known = new Set(tasks.map((task) => task.id));
      } catch {
        // Undo still reverts the status; run cancelling falls back below.
      }

      try {
        await updateIssue.mutateAsync({ id: issue.id, status: target });
      } catch {
        toast.error(t(($) => $.detail.stage_move_failed));
        return;
      }

      // Follow the promise, not per-call callbacks: the menu closes and the
      // section may unmount while the request is in flight.
      const undo = async () => {
        try {
          await updateIssue.mutateAsync({ id: issue.id, status: from });
        } catch {
          toast.error(t(($) => $.detail.stage_undo_failed));
          return;
        }
        // The column being left is the one that may have started runs.
        const handler = workflow?.steps.find((s) => s.status_key === target)?.handler;
        let cancelled = 0;
        let cancelFailed = false;
        try {
          const tasks = await qc.fetchQuery({ ...issueTasksOptions(issue.id), staleTime: 0 });
          const fresh = tasks.filter(
            (task) =>
              ACTIVE_TASK_STATUSES.includes(task.status) &&
              (known
                ? !known.has(task.id)
                : handler?.type === "agent" && task.agent_id === handler.id),
          );
          for (const task of fresh) {
            try {
              await api.cancelTask(issue.id, task.id);
              cancelled += 1;
            } catch {
              cancelFailed = true;
            }
          }
          if (cancelled > 0) qc.invalidateQueries({ queryKey: issueKeys.tasks(issue.id) });
        } catch {
          // The runs this move triggered may still be going.
          cancelFailed = true;
        }
        if (cancelFailed) {
          toast.info(t(($) => $.detail.stage_undo_runs_unstopped));
        } else {
          toast.success(t(($) => $.detail.stage_reverted, { status: labelOf(from) }));
        }
      };

      toast.success(
        direction === "accept"
          ? t(($) => $.detail.stage_accepted, { status: labelOf(target) })
          : t(($) => $.detail.stage_rejected, { status: labelOf(target) }),
        {
          duration: 10_000,
          action: { label: t(($) => $.detail.stage_undo), onClick: () => void undo() },
        },
      );
    },
    [agentRunning, issue.id, issue.status, labelOf, qc, t, targets, updateIssue, workflow],
  );

  return { targets, advance, busy: updateIssue.isPending, agentRunning };
}
