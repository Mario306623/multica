// @vitest-environment jsdom

import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enProjects from "../../locales/en/projects.json";

type Connection = { id: string; name: string };
type Binding = { connection_id: string; connection_name: string; job: string; updated_at: string };

const data = vi.hoisted(() => ({
  connections: [] as Connection[],
  jobs: [] as string[],
  binding: null as Binding | null,
  connectionsError: false,
  bindingError: false,
  jobsError: false,
  role: "owner" as "owner" | "admin" | "member",
}));

const mockPut = vi.hoisted(() => vi.fn());
const mockDelete = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-query", () => ({
  queryOptions: <T,>(options: T) => options,
  useQuery: ({ queryKey }: { queryKey: readonly unknown[] }) => {
    if (queryKey.includes("jobs")) {
      return { data: data.jobs, isLoading: false, isError: data.jobsError };
    }
    if (queryKey.includes("jenkins-connections")) {
      return { data: data.connections, isLoading: false, isError: data.connectionsError };
    }
    return { data: data.binding, isLoading: false, isError: data.bindingError };
  },
}));

vi.mock("@multica/core/jenkins/queries", () => ({
  jenkinsConnectionListOptions: (wsId: string) => ({
    queryKey: ["workspaces", wsId, "jenkins-connections", "list"],
  }),
  jenkinsJobListOptions: (wsId: string, connectionId: string) => ({
    queryKey: ["workspaces", wsId, "jenkins-connections", connectionId, "jobs"],
  }),
  projectJenkinsBindingOptions: (projectId: string) => ({
    queryKey: ["projects", projectId, "jenkins", "binding"],
  }),
  usePutProjectJenkinsBinding: () => ({ mutateAsync: mockPut }),
  useDeleteProjectJenkinsBinding: () => ({ mutateAsync: mockDelete }),
}));

vi.mock("@multica/core/paths", () => ({
  useCurrentWorkspace: () => ({ id: "workspace-1", name: "Acme", slug: "acme" }),
}));

vi.mock("@multica/core/permissions", () => ({
  useCurrentMember: () => ({ role: data.role, isLoading: false }),
}));

vi.mock("sonner", () => ({ toast: { success: toastSuccess, error: toastError } }));

import { ProjectJenkinsSection } from "./project-jenkins-section";

const TEST_RESOURCES = {
  en: { common: enCommon, projects: enProjects },
};

function Wrapper({ children }: { children: ReactNode }) {
  return (
    <I18nProvider locale="en" resources={TEST_RESOURCES}>
      {children}
    </I18nProvider>
  );
}

const CONNECTIONS: Connection[] = [
  { id: "connection-1", name: "Build server" },
  { id: "connection-2", name: "Release server" },
];

function renderSection() {
  return render(<ProjectJenkinsSection projectId="project-1" />, { wrapper: Wrapper });
}

describe("ProjectJenkinsSection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    data.role = "owner";
    data.connections = CONNECTIONS;
    data.jobs = ["portal-gray", "portal-prod"];
    data.binding = null;
    data.connectionsError = false;
    data.bindingError = false;
    data.jobsError = false;
    mockPut.mockResolvedValue(null);
    mockDelete.mockResolvedValue(undefined);
  });

  it("stays hidden from a plain member", () => {
    data.role = "member";
    renderSection();

    expect(screen.queryByText("Build target")).toBeNull();
  });

  it("says so when the build target cannot be read", () => {
    data.bindingError = true;
    renderSection();

    expect(screen.getByText("Couldn't load the build target")).toBeInTheDocument();
  });

  it("points at the workspace settings when there is no connection to pick", () => {
    data.connections = [];
    renderSection();

    expect(screen.getByText(/no Jenkins connections yet/)).toBeInTheDocument();
    expect(screen.queryByLabelText("Connection")).toBeNull();
  });

  it("binds the project to a connection and a job", async () => {
    const user = userEvent.setup();
    renderSection();

    expect(screen.getByText("Not bound")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();

    await user.click(screen.getByLabelText("Connection"));
    await user.click(await screen.findByRole("option", { name: "Build server" }));
    await user.click(screen.getByLabelText("Job"));
    await user.click(await screen.findByRole("option", { name: "portal-gray" }));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockPut).toHaveBeenCalledWith({
        connectionId: "connection-1",
        job: "portal-gray",
      }),
    );
    await waitFor(() => expect(toastSuccess).toHaveBeenCalledWith("Build target saved"));
  });

  it("shows a stored target, keeps its job selectable and writes nothing until it changes", async () => {
    const user = userEvent.setup();
    data.binding = {
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-retired",
      updated_at: "2026-12-18T00:00:00Z",
    };
    // The instance no longer lists the stored job, so it must still be shown.
    renderSection();

    expect(screen.getByText("Bound")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Clear" })).toBeEnabled();

    await user.click(screen.getByLabelText("Job"));
    expect(await screen.findByRole("option", { name: "portal-retired" })).toBeInTheDocument();
    expect(mockPut).not.toHaveBeenCalled();
  });

  it("clears the binding", async () => {
    const user = userEvent.setup();
    data.binding = {
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-gray",
      updated_at: "2026-12-18T00:00:00Z",
    };
    renderSection();

    await user.click(screen.getByRole("button", { name: "Clear" }));

    await waitFor(() => expect(mockDelete).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(toastSuccess).toHaveBeenCalledWith("Build target cleared"));
  });

  it("reports a job list the instance could not answer", async () => {
    const user = userEvent.setup();
    data.jobsError = true;
    renderSection();

    await user.click(screen.getByLabelText("Connection"));
    await user.click(await screen.findByRole("option", { name: "Build server" }));

    expect(
      await screen.findByText("Couldn't read the job list from Jenkins."),
    ).toBeInTheDocument();
  });

  it("reports a failed save", async () => {
    const user = userEvent.setup();
    mockPut.mockRejectedValue(new Error("connection is gone"));
    renderSection();

    await user.click(screen.getByLabelText("Connection"));
    await user.click(await screen.findByRole("option", { name: "Build server" }));
    await user.click(screen.getByLabelText("Job"));
    await user.click(await screen.findByRole("option", { name: "portal-gray" }));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(toastError).toHaveBeenCalledWith("connection is gone"));
  });
});
