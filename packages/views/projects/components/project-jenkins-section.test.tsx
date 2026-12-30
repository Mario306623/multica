// @vitest-environment jsdom

import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enProjects from "../../locales/en/projects.json";

type Connection = { id: string; name: string };
type Binding = {
  connection_id: string;
  connection_name: string;
  job: string;
  build_params: { name: string; value: string }[];
  updated_at: string;
};

const data = vi.hoisted(() => ({
  connections: [] as Connection[],
  jobs: [] as string[],
  binding: null as Binding | null,
  connectionsError: false,
  bindingError: false,
  jobsError: false,
  role: "owner" as "owner" | "admin" | "member",
  reduceMotion: false,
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

vi.mock("@multica/core/appearance", () => ({
  useReducedMotion: () => data.reduceMotion,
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
    data.reduceMotion = false;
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
        buildParams: [],
      }),
    );
    await waitFor(() => expect(toastSuccess).toHaveBeenCalledWith("Build target saved"));
  });

  it("saves the parameters the user fills in", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(screen.getByLabelText("Connection"));
    await user.click(await screen.findByRole("option", { name: "Build server" }));
    await user.click(screen.getByLabelText("Job"));
    await user.click(await screen.findByRole("option", { name: "portal-gray" }));
    await user.click(screen.getByRole("button", { name: "Add parameter" }));
    await user.type(await screen.findByLabelText("Parameter name"), "SEQ");
    // `user.type` reads `{{` as an escaped `{`, so the token is set as typed.
    fireEvent.change(screen.getByLabelText("Parameter value"), {
      target: { value: "{{daily_seq}}" },
    });
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockPut).toHaveBeenCalledWith({
        connectionId: "connection-1",
        job: "portal-gray",
        buildParams: [{ name: "SEQ", value: "{{daily_seq}}" }],
      }),
    );
  });

  it("keeps showing the parameters once the server reports them back", async () => {
    const user = userEvent.setup();
    const { rerender } = renderSection();

    await user.click(screen.getByLabelText("Connection"));
    await user.click(await screen.findByRole("option", { name: "Build server" }));
    await user.click(screen.getByLabelText("Job"));
    await user.click(await screen.findByRole("option", { name: "portal-gray" }));
    await user.click(screen.getByRole("button", { name: "Add parameter" }));
    await user.type(await screen.findByLabelText("Parameter name"), "SEQ");
    fireEvent.change(screen.getByLabelText("Parameter value"), {
      target: { value: "{{daily_seq}}" },
    });
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(mockPut).toHaveBeenCalledTimes(1));

    // Saving invalidates the binding, so the section re-seeds from what the
    // server stored. A parameter the server kept must still be on screen, and
    // the section must not read as edited any more.
    data.binding = {
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-gray",
      build_params: [{ name: "SEQ", value: "{{daily_seq}}" }],
      updated_at: "2026-12-30T00:00:00Z",
    };
    rerender(<ProjectJenkinsSection projectId="project-1" />);

    await waitFor(() =>
      expect(
        screen
          .getAllByLabelText("Parameter value")
          .map((input) => (input as HTMLInputElement).value),
      ).toContain("{{daily_seq}}"),
    );
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("shows the stored parameters and writes nothing until they change", () => {
    data.binding = {
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-gray",
      build_params: [{ name: "SEQ", value: "{{daily_seq}}" }],
      updated_at: "2026-12-18T00:00:00Z",
    };
    renderSection();

    expect(screen.getByLabelText("Parameter name")).toHaveValue("SEQ");
    expect(screen.getByLabelText("Parameter value")).toHaveValue("{{daily_seq}}");
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(mockPut).not.toHaveBeenCalled();
  });

  it("keeps Save disabled while a parameter has a value but no name", async () => {
    const user = userEvent.setup();
    data.binding = {
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-gray",
      build_params: [],
      updated_at: "2026-12-18T00:00:00Z",
    };
    renderSection();

    await user.click(screen.getByRole("button", { name: "Add parameter" }));
    await user.type(await screen.findByLabelText("Parameter value"), "01");

    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(mockPut).not.toHaveBeenCalled();
  });

  it("saves a parameter row the user removes", async () => {
    const user = userEvent.setup();
    data.binding = {
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-gray",
      build_params: [{ name: "SEQ", value: "01" }],
      updated_at: "2026-12-18T00:00:00Z",
    };
    renderSection();

    await user.click(screen.getByRole("button", { name: "Remove parameter" }));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockPut).toHaveBeenCalledWith({
        connectionId: "connection-1",
        job: "portal-gray",
        buildParams: [],
      }),
    );
  });

  it("shows a parameter row right away under reduced motion", async () => {
    const user = userEvent.setup();
    data.reduceMotion = true;
    renderSection();

    await user.click(screen.getByRole("button", { name: "Add parameter" }));

    // Reduced motion means no fade in: the row is there to type into without
    // waiting for an animation.
    expect(screen.getByLabelText("Parameter name")).toBeInTheDocument();
  });

  it("shows a stored target, keeps its job selectable and writes nothing until it changes", async () => {
    const user = userEvent.setup();
    data.binding = {
      connection_id: "connection-1",
      connection_name: "Build server",
      job: "portal-retired",
      build_params: [],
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
      build_params: [],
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
