// @vitest-environment jsdom

import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enProjects from "../../locales/en/projects.json";

type CredentialRow = {
  key: string;
  has_value: boolean;
  value: string;
  updated_at: string;
};

const data = vi.hoisted(() => ({
  rows: [] as Array<{
    key: string;
    has_value: boolean;
    value: string;
    updated_at: string;
  }>,
  isLoading: false,
  isError: false,
  role: "owner" as "owner" | "admin" | "member",
}));

const mockUpsert = vi.hoisted(() => vi.fn());
const mockDelete = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-query", () => ({
  queryOptions: <T,>(options: T) => options,
  useQuery: () => ({ data: data.rows, isLoading: data.isLoading, isError: data.isError }),
}));

vi.mock("@multica/core/project-credentials/queries", () => ({
  projectCredentialListOptions: (projectId: string) => ({
    queryKey: ["projects", projectId, "credentials", "list"],
  }),
  useUpsertProjectCredential: () => ({ mutateAsync: mockUpsert }),
  useDeleteProjectCredential: () => ({ mutateAsync: mockDelete }),
}));

vi.mock("@multica/core/paths", () => ({
  useCurrentWorkspace: () => ({ id: "workspace-1", name: "Acme", slug: "acme" }),
}));

vi.mock("@multica/core/permissions", () => ({
  useCurrentMember: () => ({ role: data.role, isLoading: false }),
}));

vi.mock("sonner", () => ({ toast: { success: toastSuccess, error: toastError } }));

import { ProjectCredentialsSection } from "./project-credentials-section";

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

const ALL_KEYS = ["JENKINS_URL", "JENKINS_JOB", "JENKINS_USER", "JENKINS_API_TOKEN"];

// The server reports the build target in the clear and keeps the token sealed,
// so a stored row carries a value for the first three keys only.
const STORED_VALUES: Record<string, string> = {
  JENKINS_URL: "https://jenkins.example.com",
  JENKINS_JOB: "portal-gray",
  JENKINS_USER: "ci",
};

function storedRow(key: string): CredentialRow {
  return {
    key,
    has_value: true,
    value: STORED_VALUES[key] ?? "",
    updated_at: "2026-12-18T00:00:00Z",
  };
}

function renderSection() {
  return render(<ProjectCredentialsSection projectId="project-1" />, {
    wrapper: Wrapper,
  });
}

describe("ProjectCredentialsSection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    data.role = "owner";
    data.isLoading = false;
    data.isError = false;
    data.rows = [];
    mockUpsert.mockResolvedValue({});
    mockDelete.mockResolvedValue(undefined);
  });

  it("asks for all four values before it writes anything", async () => {
    const user = userEvent.setup();
    renderSection();

    expect(screen.getByText("Not stored")).toBeInTheDocument();
    await user.type(
      screen.getByLabelText("Jenkins URL"),
      "https://jenkins.example.com",
    );
    await user.click(screen.getByRole("button", { name: "Save" }));

    expect(screen.getByText(/Store all four values/)).toBeInTheDocument();
    expect(mockUpsert).not.toHaveBeenCalled();
  });

  it("writes every typed value and reports the save", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.type(
      screen.getByLabelText("Jenkins URL"),
      "https://jenkins.example.com",
    );
    await user.type(screen.getByLabelText("Job name"), "portal-gray");
    await user.type(screen.getByLabelText("User"), "ci");
    await user.type(screen.getByLabelText("API token"), "token-1");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(mockUpsert).toHaveBeenCalledTimes(4));
    expect(mockUpsert).toHaveBeenCalledWith({
      key: "JENKINS_URL",
      value: "https://jenkins.example.com",
    });
    expect(mockUpsert).toHaveBeenCalledWith({
      key: "JENKINS_JOB",
      value: "portal-gray",
    });
    expect(mockUpsert).toHaveBeenCalledWith({ key: "JENKINS_USER", value: "ci" });
    expect(mockUpsert).toHaveBeenCalledWith({
      key: "JENKINS_API_TOKEN",
      value: "token-1",
    });
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Build credentials saved"),
    );
  });

  it("shows a stored build target, keeps the token masked and replaces only what is typed again", async () => {
    const user = userEvent.setup();
    data.rows = ALL_KEYS.map(storedRow);
    renderSection();

    expect(screen.getByText("Stored")).toBeInTheDocument();
    expect(screen.getByDisplayValue("https://jenkins.example.com")).toBeInTheDocument();
    expect(screen.getByDisplayValue("portal-gray")).toBeInTheDocument();
    expect(screen.getByDisplayValue("ci")).toBeInTheDocument();
    expect(screen.getAllByDisplayValue("••••••••")).toHaveLength(1);
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();

    await user.click(screen.getByRole("button", { name: "Replace values" }));
    await user.type(screen.getByLabelText("API token"), "token-2");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(mockUpsert).toHaveBeenCalledTimes(1));
    expect(mockUpsert).toHaveBeenCalledWith({
      key: "JENKINS_API_TOKEN",
      value: "token-2",
    });
  });

  it("masks a stored key the server does not report in the clear", () => {
    data.rows = ALL_KEYS.map((key) => ({ ...storedRow(key), value: "" }));
    renderSection();

    expect(screen.getAllByDisplayValue("••••••••")).toHaveLength(4);
  });

  it("cancels a replacement without writing", async () => {
    const user = userEvent.setup();
    data.rows = ALL_KEYS.map(storedRow);
    renderSection();

    await user.click(screen.getByRole("button", { name: "Replace values" }));
    await user.type(screen.getByLabelText("User"), "other");
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(mockUpsert).not.toHaveBeenCalled();
    expect(screen.getAllByDisplayValue("••••••••")).toHaveLength(1);
    expect(screen.getByDisplayValue("ci")).toBeInTheDocument();
  });

  it("clears every stored key", async () => {
    const user = userEvent.setup();
    data.rows = ALL_KEYS.map(storedRow);
    renderSection();

    await user.click(screen.getByRole("button", { name: "Clear" }));

    await waitFor(() => expect(mockDelete).toHaveBeenCalledTimes(4));
    for (const key of ALL_KEYS) expect(mockDelete).toHaveBeenCalledWith(key);
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Build credentials cleared"),
    );
  });

  it("treats a half-stored group as not stored and keeps it editable", () => {
    data.rows = ALL_KEYS.slice(0, 3).map(storedRow);
    renderSection();

    expect(screen.getByText("Not stored")).toBeInTheDocument();
    expect(screen.getByLabelText("API token")).toBeEnabled();
  });

  it("stays hidden from a plain member", () => {
    data.role = "member";
    renderSection();

    expect(screen.queryByText("Build credentials")).toBeNull();
  });

  it("says so when the list cannot be read", () => {
    data.isError = true;
    renderSection();

    expect(
      screen.getByText("Couldn't load the build credentials"),
    ).toBeInTheDocument();
  });
});
