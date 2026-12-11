import type { QuickAction } from "../types";

/**
 * Whether an action belongs on an issue in the given status.
 *
 * Mirrors `quickActionAppliesToStatus` in server/internal/handler/quick_action.go:
 * an empty scope is unscoped, otherwise the issue's status key must be listed.
 * Keep the two in step — the server refuses a mismatch on run and render, so a
 * filter that drifts shows a button that would have been rejected.
 */
export function quickActionAppliesToStatus(
  action: Pick<QuickAction, "status_keys">,
  status: string,
): boolean {
  if (!action.status_keys?.length) return true;
  return action.status_keys.includes(status);
}

/**
 * The actions that apply to an issue's status.
 *
 * Status is a property of the issue, not of the viewer, so everyone looking at
 * one issue sees the same list. That distinction is why this filter exists while
 * per-viewer permission filtering was removed (see the contract notes in
 * server/internal/handler/quick_action.go): permissions split two people's
 * sidebar with no explanation, a stage-specific button does not.
 */
export function applicableQuickActions<T extends Pick<QuickAction, "status_keys">>(
  actions: readonly T[],
  status: string | undefined,
): T[] {
  // Without a status to compare against there is nothing to hide; the run
  // endpoint is still the authority.
  if (!status) return [...actions];
  return actions.filter((action) => quickActionAppliesToStatus(action, status));
}
