/**
 * Localized project label for web/desktop. A personal space stores a fixed
 * literal title as the server's back-compat fallback, but it is named by the
 * viewer's language, so the caller's own personal space renders the
 * "My Space" string instead of the title wherever a project is named.
 */
import { useCallback } from "react";
import type { Project } from "@multica/core/types";
import { isOwnPersonalSpace } from "@multica/core/projects";
import { useAuthStore } from "@multica/core/auth";
import { useT } from "../../i18n";

export function useProjectLabel() {
  const userId = useAuthStore((s) => s.user?.id ?? null);
  const { t } = useT("projects");
  // Memoized so lists can keep it in a `useMemo` dependency list without
  // recomputing on every render.
  return useCallback(
    (
      project: Pick<Project, "title" | "personal_owner_id"> | null | undefined,
    ): string => {
      if (!project) return "";
      return isOwnPersonalSpace(project, userId) ? t(($) => $.page.personal_space) : project.title;
    },
    [userId, t],
  );
}
