import { describe, expect, it } from "vitest";
import {
  browsableProjects,
  isPersonalProject,
  isProjectArchived,
  personalSpaceFirst,
  selectableProjects,
} from "./archive";

describe("browsableProjects", () => {
  const live = { id: "live", personal_owner_id: null };
  const mine = { id: "mine", personal_owner_id: "u1" };
  const theirs = { id: "theirs", personal_owner_id: "u2" };

  it("rows the viewer's own personal space beside the ordinary ones", () => {
    expect(browsableProjects([live, mine, theirs], "u1")).toEqual([live, mine]);
  });

  it("hides every personal space without a viewer", () => {
    expect(browsableProjects([live, mine, theirs])).toEqual([live]);
  });
});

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

  it("offers the viewer's own personal space but never another's", () => {
    expect(selectableProjects([live, personal])).toEqual([live]);
    expect(selectableProjects([live, personal], null, "u1")).toEqual([live, personal]);
    expect(selectableProjects([live, personal], null, "u2")).toEqual([live]);
    expect(selectableProjects([live, personal], "personal")).toEqual([live]);
    expect(isPersonalProject(personal)).toBe(true);
    expect(isPersonalProject(live)).toBe(false);
  });

  it("keeps an archived own personal space out unless it is selected", () => {
    const archivedMine = { ...personal, archived_at: "2026-01-01T00:00:00Z" };
    expect(selectableProjects([live, archivedMine], null, "u1")).toEqual([live]);
    expect(selectableProjects([live, archivedMine], "personal", "u1")).toEqual([live, archivedMine]);
  });
});

describe("personalSpaceFirst", () => {
  const live = { id: "live", personal_owner_id: null };
  const mine = { id: "mine", personal_owner_id: "u1" };
  const other = { id: "other", personal_owner_id: "u2" };

  it("moves the viewer's own space to the head, keeping the rest in order", () => {
    expect(personalSpaceFirst([live, mine, other], "u1")).toEqual([mine, live, other]);
  });

  it("leaves the list alone without a personal space or a viewer", () => {
    expect(personalSpaceFirst([live, other], "u1")).toEqual([live, other]);
    expect(personalSpaceFirst([live, mine])).toEqual([live, mine]);
  });
});
