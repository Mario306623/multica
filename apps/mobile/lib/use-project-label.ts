/**
 * Localized project label for mobile. A personal space stores a fixed literal
 * title (server back-compat fallback) but is named by the viewer's language, so
 * the own personal space renders the "My Space" string instead of the title.
 */
import type { Project } from "@multica/core/types";
import { isOwnPersonalSpace } from "@multica/core/projects";
import { useAuthStore } from "@/data/auth-store";
import { useT } from "@/lib/i18n";

export function useProjectLabel() {
  const userId = useAuthStore((s) => s.user?.id ?? null);
  const { t } = useT("projects");
  return (
    project: Pick<Project, "title" | "personal_owner_id"> | null | undefined,
  ): string => {
    if (!project) return "";
    return isOwnPersonalSpace(project, userId) ? t("personal_space") : project.title;
  };
}
