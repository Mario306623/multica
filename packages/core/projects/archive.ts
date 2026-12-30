import type { Project } from "../types";

/** An archived project stays readable but is no longer offered as a choice. */
export function isProjectArchived(project: Pick<Project, "archived_at"> | null | undefined): boolean {
  return !!project?.archived_at;
}

/**
 * A personal-space project (the private, self-only "我的空间" every member gets
 * per workspace). Its owner may pick it in project pickers like any ordinary
 * project; everyone else never sees it, and its stored title follows the language
 * at creation time, so label it through i18n (see isOwnPersonalSpace).
 */
export function isPersonalProject(project: Pick<Project, "personal_owner_id"> | null | undefined): boolean {
  return !!project?.personal_owner_id;
}

/**
 * Whether `project` is the personal space belonging to `userId`. Consumers use
 * this to render the label from i18n ("我的空间" / "My Space") instead of the
 * stored title, which only reflects the language at creation time.
 */
export function isOwnPersonalSpace(
  project: Pick<Project, "personal_owner_id"> | null | undefined,
  userId?: string | null,
): boolean {
  return !!userId && !!project?.personal_owner_id && project.personal_owner_id === userId;
}

/**
 * The projects a member browses: every ordinary project plus their own personal
 * space, never another member's. Consumers still apply their own archived,
 * status and ownership filters on top of this.
 */
export function browsableProjects<T extends Pick<Project, "personal_owner_id">>(
  projects: readonly T[],
  userId?: string | null,
): T[] {
  return projects.filter((p) => !p.personal_owner_id || p.personal_owner_id === userId);
}

/**
 * The projects a picker should offer: everything not archived, plus the
 * viewer's own personal space and the currently selected one so an issue
 * already in an archived project still shows its value. Another member's
 * personal space is never an option.
 */
export function selectableProjects<T extends Pick<Project, "id" | "archived_at" | "personal_owner_id">>(
  projects: readonly T[],
  selectedId?: string | null,
  userId?: string | null,
): T[] {
  return projects.filter(
    (p) =>
      (!isPersonalProject(p) || p.personal_owner_id === userId) &&
      (!isProjectArchived(p) || p.id === selectedId),
  );
}

/**
 * Puts the viewer's own personal space at the head of an already-filtered
 * picker list, so "我的空间" is easy to find wherever projects are offered.
 */
export function personalSpaceFirst<T extends Pick<Project, "personal_owner_id">>(
  projects: readonly T[],
  userId?: string | null,
): T[] {
  const own = projects.find((p) => isOwnPersonalSpace(p, userId));
  if (!own) return [...projects];
  return [own, ...projects.filter((p) => p !== own)];
}
