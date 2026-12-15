// @vitest-environment node
import { describe, it, expect } from "vitest";
import {
  EMPTY_WORKSPACE_CREDENTIALS,
  WorkspaceCredentialListResponseSchema,
  WorkspaceCredentialSchema,
  WorkspaceCredentialValueSchema,
} from "./schemas";
import { parseWithFallback } from "./schema";

// The list is the only credential payload the page reads on its own, so a
// drifted response must degrade to "no credentials" rather than to a crash or
// to a row the UI would render as if it had a value.
const LIST_FALLBACK = { credentials: EMPTY_WORKSPACE_CREDENTIALS };

describe("workspace credential response compatibility", () => {
  it("reads the stored keys the server reports", () => {
    const parsed = WorkspaceCredentialListResponseSchema.parse({
      credentials: [
        { key: "GITLAB_TOKEN", has_value: true, updated_at: "2026-08-14T00:00:00Z" },
        { key: "JENKINS_TOKEN", has_value: false, updated_at: "" },
      ],
    });
    expect(parsed.credentials).toEqual([
      { key: "GITLAB_TOKEN", has_value: true, updated_at: "2026-08-14T00:00:00Z" },
      { key: "JENKINS_TOKEN", has_value: false, updated_at: "" },
    ]);
  });

  it("defaults what an older server omits", () => {
    const parsed = WorkspaceCredentialSchema.parse({ key: "GITLAB_TOKEN" });
    expect(parsed.has_value).toBe(false);
    expect(parsed.updated_at).toBe("");
    for (const has_value of [null, 42, "yes"]) {
      expect(WorkspaceCredentialSchema.parse({ key: "K", has_value }).has_value).toBe(false);
    }
  });

  it("treats a response without a credential list as an empty workspace", () => {
    expect(WorkspaceCredentialListResponseSchema.parse({}).credentials).toEqual([]);
  });

  it.each<[string, unknown]>([
    ["a null body", null],
    ["a list instead of an object", []],
    ["a credential list that is not a list", { credentials: "nope" }],
    ["a row whose name is not text", { credentials: [{ key: 42 }] }],
    ["a row that is not an object", { credentials: ["GITLAB_TOKEN"] }],
  ])("falls back to no credentials for %s", (_reason, raw) => {
    expect(
      parseWithFallback(raw, WorkspaceCredentialListResponseSchema, LIST_FALLBACK, {
        endpoint: "GET /api/workspaces/:id/credentials",
      }),
    ).toEqual(LIST_FALLBACK);
  });

  it("reads a revealed value and defaults an incomplete one", () => {
    expect(
      WorkspaceCredentialValueSchema.parse({ key: "GITLAB_TOKEN", value: "glpat-1" }),
    ).toEqual({ key: "GITLAB_TOKEN", value: "glpat-1" });
    expect(WorkspaceCredentialValueSchema.parse({})).toEqual({ key: "", value: "" });
  });
});
