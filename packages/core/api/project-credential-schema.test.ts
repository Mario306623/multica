// @vitest-environment node
import { describe, it, expect } from "vitest";
import {
  EMPTY_PROJECT_CREDENTIALS,
  ProjectCredentialListResponseSchema,
  ProjectCredentialSchema,
} from "./schemas";
import { parseWithFallback } from "./schema";

// The list is the only credential payload the project page reads on its own,
// so a drifted response must degrade to "no credentials" rather than to a
// crash or to a row the UI would render as if it had a value.
const LIST_FALLBACK = { credentials: EMPTY_PROJECT_CREDENTIALS };

describe("project credential response compatibility", () => {
  it("reads the stored keys the server reports", () => {
    const parsed = ProjectCredentialListResponseSchema.parse({
      credentials: [
        {
          key: "JENKINS_URL",
          has_value: true,
          value: "https://jenkins.example.com",
          updated_at: "2026-12-18T00:00:00Z",
        },
        { key: "JENKINS_JOB", has_value: false, updated_at: "" },
      ],
    });
    expect(parsed.credentials).toEqual([
      {
        key: "JENKINS_URL",
        has_value: true,
        value: "https://jenkins.example.com",
        updated_at: "2026-12-18T00:00:00Z",
      },
      { key: "JENKINS_JOB", has_value: false, value: "", updated_at: "" },
    ]);
  });

  it("defaults what an older server omits", () => {
    const parsed = ProjectCredentialSchema.parse({ key: "JENKINS_URL" });
    expect(parsed.has_value).toBe(false);
    expect(parsed.value).toBe("");
    expect(parsed.updated_at).toBe("");
    for (const has_value of [null, 42, "yes"]) {
      expect(ProjectCredentialSchema.parse({ key: "K", has_value }).has_value).toBe(false);
    }
  });

  it("treats a response without a credential list as an empty project", () => {
    expect(ProjectCredentialListResponseSchema.parse({}).credentials).toEqual([]);
  });

  it.each<[string, unknown]>([
    ["a null body", null],
    ["a list instead of an object", []],
    ["a credential list that is not a list", { credentials: "nope" }],
    ["a row whose name is not text", { credentials: [{ key: 42 }] }],
    ["a row whose value is not text", { credentials: [{ key: "JENKINS_URL", value: 42 }] }],
    ["a row that is not an object", { credentials: ["JENKINS_URL"] }],
  ])("falls back to no credentials for %s", (_reason, raw) => {
    expect(
      parseWithFallback(raw, ProjectCredentialListResponseSchema, LIST_FALLBACK, {
        endpoint: "GET /api/projects/:id/credentials",
      }),
    ).toEqual(LIST_FALLBACK);
  });
});
