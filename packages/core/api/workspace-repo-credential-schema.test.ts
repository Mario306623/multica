// @vitest-environment node
import { describe, it, expect } from "vitest";
import {
  EMPTY_WORKSPACE_REPO_CREDENTIALS,
  WorkspaceRepoCredentialListResponseSchema,
  WorkspaceRepoCredentialSchema,
  WorkspaceRepoCredentialValueSchema,
} from "./schemas";
import { parseWithFallback } from "./schema";

// The list is the only repository credential payload the page reads on its own,
// so a drifted response must degrade to "no credentials" rather than to a crash
// or to a row the UI would render as if it had a value.
const LIST_FALLBACK = { credentials: EMPTY_WORKSPACE_REPO_CREDENTIALS };

describe("repository credential response compatibility", () => {
  it("reads the stored repositories the server reports", () => {
    const parsed = WorkspaceRepoCredentialListResponseSchema.parse({
      credentials: [
        { repo_identity: "git.example.com/acme/api", has_value: true, updated_at: "2026-08-14T00:00:00Z" },
        { repo_identity: "git.example.com/acme/web", has_value: false, updated_at: "" },
      ],
    });
    expect(parsed.credentials).toEqual([
      { repo_identity: "git.example.com/acme/api", has_value: true, updated_at: "2026-08-14T00:00:00Z" },
      { repo_identity: "git.example.com/acme/web", has_value: false, updated_at: "" },
    ]);
  });

  it("defaults what an older server omits", () => {
    const parsed = WorkspaceRepoCredentialSchema.parse({ repo_identity: "git.example.com/acme/api" });
    expect(parsed.has_value).toBe(false);
    expect(parsed.updated_at).toBe("");
    for (const has_value of [null, 42, "yes"]) {
      expect(
        WorkspaceRepoCredentialSchema.parse({ repo_identity: "k", has_value }).has_value,
      ).toBe(false);
    }
  });

  it("treats a response without a credential list as an empty workspace", () => {
    expect(WorkspaceRepoCredentialListResponseSchema.parse({}).credentials).toEqual([]);
  });

  it.each<[string, unknown]>([
    ["a null body", null],
    ["a list instead of an object", []],
    ["a credential list that is not a list", { credentials: "nope" }],
    ["a row whose identity is not text", { credentials: [{ repo_identity: 42 }] }],
    ["a row that is not an object", { credentials: ["git.example.com/acme/api"] }],
  ])("falls back to no credentials for %s", (_reason, raw) => {
    expect(
      parseWithFallback(raw, WorkspaceRepoCredentialListResponseSchema, LIST_FALLBACK, {
        endpoint: "GET /api/workspaces/:id/repo-credentials",
      }),
    ).toEqual(LIST_FALLBACK);
  });

  it("reads a revealed value and defaults an incomplete one", () => {
    expect(
      WorkspaceRepoCredentialValueSchema.parse({
        repo_identity: "git.example.com/acme/api",
        value: "glpat-1",
      }),
    ).toEqual({ repo_identity: "git.example.com/acme/api", value: "glpat-1" });
    expect(WorkspaceRepoCredentialValueSchema.parse({})).toEqual({ repo_identity: "", value: "" });
  });
});
