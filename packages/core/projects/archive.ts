import type { Project } from "../types";

/** An archived project stays readable but is no longer offered as a choice. */
export function isProjectArchived(project: Pick<Project, "archived_at"> | null | undefined): boolean {
  return !!project?.archived_at;
}

/**
 * A personal-space project (the private, self-only "我的空间" every member gets
 * per workspace). It is the filing default for issues created without a
 * project, so it never appears as a choice in a picker: browse it through the
 * Projects list or the sidebar instead, where only its owner sees it.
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
 * The projects a picker should offer: everything not archived and not a personal
 * space, plus the currently selected one so an issue already in an archived
 * project still shows its value.
 */
export function selectableProjects<T extends Pick<Project, "id" | "archived_at" | "personal_owner_id">>(
  projects: readonly T[],
  selectedId?: string | null,
): T[] {
  return projects.filter(
    (p) => !isPersonalProject(p) && (!isProjectArchived(p) || p.id === selectedId),
  );
}
