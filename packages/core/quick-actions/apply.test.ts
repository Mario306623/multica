// @vitest-environment node
import { describe, expect, it } from "vitest";

import { applicableQuickActions, quickActionAppliesToStatus } from "./apply";

const action = (statusKeys: string[]) => ({ status_keys: statusKeys });

describe("quickActionAppliesToStatus", () => {
  it("treats an empty scope as every status", () => {
    expect(quickActionAppliesToStatus(action([]), "in_review")).toBe(true);
  });

  it("matches only the listed keys", () => {
    const scoped = action(["in_review", "releasing"]);
    expect(quickActionAppliesToStatus(scoped, "in_review")).toBe(true);
    expect(quickActionAppliesToStatus(scoped, "releasing")).toBe(true);
    expect(quickActionAppliesToStatus(scoped, "todo")).toBe(false);
  });

  it("reads a missing scope as unscoped, matching an older server", () => {
    expect(quickActionAppliesToStatus({} as never, "todo")).toBe(true);
  });
});

describe("applicableQuickActions", () => {
  const any = { status_keys: [], name: "any" };
  const review = { status_keys: ["in_review"], name: "review" };

  it("keeps the unscoped ones and drops the mismatched ones", () => {
    expect(applicableQuickActions([any, review], "todo").map((a) => a.name)).toEqual(["any"]);
    expect(applicableQuickActions([any, review], "in_review").map((a) => a.name)).toEqual([
      "any",
      "review",
    ]);
  });

  it("returns everything when there is no status to compare against", () => {
    expect(applicableQuickActions([any, review], undefined)).toHaveLength(2);
  });

  it("does not mutate the input", () => {
    const source = [any, review];
    expect(applicableQuickActions(source, undefined)).not.toBe(source);
    expect(source).toHaveLength(2);
  });
});
