// @vitest-environment node
import { describe, it, expect } from "vitest";
import {
  EMPTY_JENKINS_CONNECTIONS,
  JenkinsConnectionListResponseSchema,
  JenkinsConnectionSchema,
  JenkinsJobListResponseSchema,
  ProjectJenkinsBindingResponseSchema,
} from "./schemas";
import { parseWithFallback } from "./schema";

// A workspace connection list and a project binding are what the settings tab
// and the project page render on their own, so a drifted response must degrade
// to "no connections" / "no binding" rather than to a crash or to a row the UI
// would render as if it were usable. A connection without an id is unusable,
// so it fails the schema instead of being half-rendered.
const LIST_FALLBACK = { connections: EMPTY_JENKINS_CONNECTIONS };

describe("workspace Jenkins connection response compatibility", () => {
  it("reads the connections the server reports", () => {
    const parsed = JenkinsConnectionListResponseSchema.parse({
      connections: [
        {
          id: "connection-1",
          name: "Build server",
          url: "https://jenkins.example.com",
          username: "ci",
          has_token: true,
          projects: 2,
          updated_at: "2026-12-18T00:00:00Z",
        },
      ],
    });
    expect(parsed.connections).toEqual([
      {
        id: "connection-1",
        name: "Build server",
        url: "https://jenkins.example.com",
        username: "ci",
        has_token: true,
        projects: 2,
        updated_at: "2026-12-18T00:00:00Z",
      },
    ]);
  });

  it("defaults what an older server omits", () => {
    const parsed = JenkinsConnectionSchema.parse({ id: "connection-1" });
    expect(parsed.name).toBe("");
    expect(parsed.url).toBe("");
    expect(parsed.username).toBe("");
    expect(parsed.has_token).toBe(false);
    expect(parsed.projects).toBe(0);
    expect(parsed.updated_at).toBe("");
    for (const has_token of [null, 42, "yes"]) {
      expect(
        JenkinsConnectionSchema.parse({ id: "connection-1", has_token }).has_token,
      ).toBe(false);
    }
  });

  it("treats a response without a connection list as an empty workspace", () => {
    expect(JenkinsConnectionListResponseSchema.parse({}).connections).toEqual([]);
  });

  it.each<[string, unknown]>([
    ["a null body", null],
    ["a list instead of an object", []],
    ["a connection list that is not a list", { connections: "nope" }],
    ["a row without an id", { connections: [{ name: "Build server" }] }],
    ["a row whose id is not text", { connections: [{ id: 42 }] }],
    ["a row that is not an object", { connections: ["connection-1"] }],
  ])("falls back to no connections for %s", (_reason, raw) => {
    expect(
      parseWithFallback(raw, JenkinsConnectionListResponseSchema, LIST_FALLBACK, {
        endpoint: "GET /api/workspaces/:id/jenkins/connections",
      }),
    ).toEqual(LIST_FALLBACK);
  });
});

describe("Jenkins job list response compatibility", () => {
  it("reads the job names the server reports", () => {
    expect(
      JenkinsJobListResponseSchema.parse({ jobs: ["folder/portal-gray", "portal-prod"] })
        .jobs,
    ).toEqual(["folder/portal-gray", "portal-prod"]);
  });

  it("treats a response without jobs as an empty instance", () => {
    expect(JenkinsJobListResponseSchema.parse({}).jobs).toEqual([]);
  });

  it.each<[string, unknown]>([
    ["a null body", null],
    ["a job list that is not a list", { jobs: "nope" }],
    ["a job name that is not text", { jobs: [42] }],
  ])("falls back to no jobs for %s", (_reason, raw) => {
    expect(
      parseWithFallback(raw, JenkinsJobListResponseSchema, { jobs: [] }, {
        endpoint: "GET /api/workspaces/:id/jenkins/connections/:connectionId/jobs",
      }),
    ).toEqual({ jobs: [] });
  });
});

describe("project Jenkins binding response compatibility", () => {
  it("reads the binding the server reports", () => {
    expect(
      ProjectJenkinsBindingResponseSchema.parse({
        binding: {
          connection_id: "connection-1",
          connection_name: "Build server",
          job: "portal-gray",
          build_params: [{ name: "SEQ", value: "{{daily_seq}}" }],
          updated_at: "2026-12-18T00:00:00Z",
        },
      }).binding,
    ).toEqual({
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-gray",
      build_params: [{ name: "SEQ", value: "{{daily_seq}}" }],
      updated_at: "2026-12-18T00:00:00Z",
    });
  });

  it("reads a binding from a server that sends no parameters as a job that takes none", () => {
    const parsed = ProjectJenkinsBindingResponseSchema.parse({
      binding: { connection_id: "connection-1", job: "portal-gray" },
    });
    expect(parsed.binding?.build_params).toEqual([]);
  });

  it.each<[string, unknown]>([
    ["a parameter list that is not a list", "nope"],
    ["a row that is not an object", [42]],
    ["a row whose name is not text", [{ name: 42 }]],
  ])("drops %s rather than the build target", (_reason, build_params) => {
    const parsed = ProjectJenkinsBindingResponseSchema.parse({
      binding: { connection_id: "connection-1", job: "portal-gray", build_params },
    });
    expect(parsed.binding?.job).toBe("portal-gray");
    expect(parsed.binding?.build_params).toEqual([]);
  });

  it("reads an unbound project as no binding", () => {
    expect(ProjectJenkinsBindingResponseSchema.parse({ binding: null }).binding).toBeNull();
    expect(ProjectJenkinsBindingResponseSchema.parse({}).binding).toBeNull();
  });

  it.each<[string, unknown]>([
    ["a null body", null],
    ["a binding without a connection", { binding: { job: "portal-gray" } }],
    ["a binding whose job is not text", { binding: { connection_id: "c", job: 42 } }],
    ["a binding that is not an object", { binding: "portal-gray" }],
  ])("falls back to no binding for %s", (_reason, raw) => {
    expect(
      parseWithFallback(raw, ProjectJenkinsBindingResponseSchema, { binding: null }, {
        endpoint: "GET /api/projects/:id/jenkins",
      }),
    ).toEqual({ binding: null });
  });
});
