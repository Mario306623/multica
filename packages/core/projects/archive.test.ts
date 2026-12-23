import { describe, expect, it } from "vitest";
import { isPersonalProject, isProjectArchived, selectableProjects } from "./archive";

describe("selectableProjects", () => {
  const live = { id: "live", archived_at: null, personal_owner_id: null };
  const archived = { id: "archived", archived_at: "2026-01-01T00:00:00Z", personal_owner_id: null };
  const personal = { id: "personal", archived_at: null, personal_owner_id: "u1" };

  it("drops archived projects", () => {
    expect(selectableProjects([live, archived])).toEqual([live]);
    expect(isProjectArchived(archived)).toBe(true);
    expect(isProjectArchived(live)).toBe(false);
  });

  it("keeps the archived project that is already selected", () => {
    expect(selectableProjects([live, archived], "archived")).toEqual([live, archived]);
  });

  it("never offers a personal space, even when it is the selection", () => {
    expect(selectableProjects([live, personal])).toEqual([live]);
    expect(selectableProjects([live, personal], "personal")).toEqual([live]);
    expect(isPersonalProject(personal)).toBe(true);
    expect(isPersonalProject(live)).toBe(false);
  });
});
