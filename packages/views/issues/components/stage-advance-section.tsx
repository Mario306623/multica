"use client";

import { useState } from "react";
import { CircleCheck, Loader2, XCircle } from "@multica/ui/icons";
import { useIssueStatuses } from "@multica/core/issue-statuses/hooks";
import { useWorkspaceId } from "@multica/core/hooks";
import type { Issue } from "@multica/core/types";
import { Tooltip, TooltipContent, TooltipTrigger } from "@multica/ui/components/ui/tooltip";
import { cn } from "@multica/ui/lib/utils";
import type { MenuPrimitives } from "../../common/menu-primitives";
import { useT } from "../../i18n";
import { useStatusLabel } from "../utils/status-label";
import { useStageAdvance } from "../hooks/use-stage-advance";
import { StatusIcon } from "./status-icon";
import { IssueSidebarCollapsible, IssueSidebarSectionHeader } from "./issue-sidebar-section";

// UI for one-click stage advance. The move/undo logic lives in
// use-stage-advance; this file only decides what is offered where:
// a two-row section in the issue sidebar, and two entries in the shared
// issue actions menu (board card, list row, header). Nothing renders when
// the issue does not sit on a human workflow step.

type StageIssue = Pick<Issue, "id" | "status" | "project_id">;

function useStageAdvanceView(issue: StageIssue) {
  const { t } = useT("issues");
  const wsId = useWorkspaceId();
  const labelOf = useStatusLabel(wsId);
  const { categoryOf, colorOf, iconOf } = useIssueStatuses(wsId);
  const { targets, advance, busy, agentRunning } = useStageAdvance(issue);
  const hasAny = !!targets.accept || !!targets.reject;
  return { t, labelOf, categoryOf, colorOf, iconOf, targets, advance, busy, agentRunning, hasAny };
}

export function StageAdvanceSection({ issue }: { issue: StageIssue }) {
  const { t, labelOf, categoryOf, colorOf, iconOf, targets, advance, busy, agentRunning, hasAny } = useStageAdvanceView(issue);
  const [open, setOpen] = useState(true);

  if (!hasAny) return null;
  const count = (targets.accept ? 1 : 0) + (targets.reject ? 1 : 0);

  const row = (
    kind: "accept" | "reject",
  ) => {
    const target = kind === "accept" ? targets.accept : targets.reject;
    if (!target) return null;
    const disabled = busy || agentRunning;
    const body = (
      <button
        type="button"
        disabled={disabled}
        onClick={() => void advance(kind)}
        className={cn(
          "group flex w-full items-center gap-2 rounded-md px-2 py-2 text-left text-caption transition-colors",
          "hover:bg-accent/50 disabled:cursor-default disabled:opacity-60",
        )}
      >
        {busy ? (
          <Loader2 className="size-3.5 shrink-0 animate-spin text-muted-foreground" />
        ) : kind === "accept" ? (
          <CircleCheck className="size-3.5 shrink-0 text-success" />
        ) : (
          <XCircle className="size-3.5 shrink-0 text-destructive" />
        )}
        <span className="min-w-0 flex-1 truncate">
          {kind === "accept" ? t(($) => $.detail.stage_accept) : t(($) => $.detail.stage_reject)}
        </span>
        <span className="flex min-w-0 shrink-0 items-center gap-1 text-muted-foreground">
          <StatusIcon
            status={target}
            category={categoryOf(target)}
            color={colorOf(target)}
            icon={iconOf(target)}
            className="size-3 shrink-0"
          />
          <span className="max-w-28 truncate">{labelOf(target)}</span>
        </span>
      </button>
    );
    return (
      <Tooltip key={kind}>
        <TooltipTrigger render={<div>{body}</div>} />
        <TooltipContent side="left">
          {agentRunning
            ? t(($) => $.detail.stage_running_tooltip)
            : kind === "accept"
              ? t(($) => $.detail.stage_accept_tooltip, { status: labelOf(target) })
              : t(($) => $.detail.stage_reject_tooltip, { status: labelOf(target) })}
        </TooltipContent>
      </Tooltip>
    );
  };

  return (
    <div>
      <IssueSidebarSectionHeader title={t(($) => $.detail.section_stage_advance)} count={count} open={open} onOpenChange={setOpen} />
      <IssueSidebarCollapsible open={open}>
        <div className="space-y-0.5 px-2">
          {row("accept")}
          {row("reject")}
        </div>
      </IssueSidebarCollapsible>
    </div>
  );
}

/** The same two moves as entries of the issue actions menu. */
export function StageAdvanceMenuItems({ issue, primitives: P }: { issue: StageIssue; primitives: MenuPrimitives }) {
  const { t, labelOf, targets, advance, busy, agentRunning, hasAny } = useStageAdvanceView(issue);
  if (!hasAny) return null;
  return (
    <>
      {targets.accept && (
        <P.Item disabled={busy || agentRunning} onClick={() => void advance("accept")}>
          <CircleCheck className="h-3.5 w-3.5 text-success" />
          {t(($) => $.actions.stage_accept, { status: labelOf(targets.accept) })}
        </P.Item>
      )}
      {targets.reject && (
        <P.Item disabled={busy || agentRunning} onClick={() => void advance("reject")}>
          <XCircle className="h-3.5 w-3.5 text-destructive" />
          {t(($) => $.actions.stage_reject, { status: labelOf(targets.reject) })}
        </P.Item>
      )}
    </>
  );
}
