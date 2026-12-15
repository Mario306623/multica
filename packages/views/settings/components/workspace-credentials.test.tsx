// @vitest-environment jsdom

import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enSettings from "../../locales/en/settings.json";
import enAgents from "../../locales/en/agents.json";

type CredentialRow = { key: string; has_value: boolean; updated_at: string };

const data = vi.hoisted(() => ({
  rows: [] as Array<{ key: string; has_value: boolean; updated_at: string }>,
  isLoading: false,
  isError: false,
  role: "owner" as "owner" | "admin" | "member",
}));

const mockUpsert = vi.hoisted(() => vi.fn());
const mockDelete = vi.hoisted(() => vi.fn());
const mockReveal = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-query", () => ({
  queryOptions: <T,>(options: T) => options,
  useQuery: () => ({ data: data.rows, isLoading: data.isLoading, isError: data.isError }),
}));

vi.mock("@multica/core/workspace/queries", () => ({
  memberListOptions: (wsId: string) => ({ queryKey: ["workspaces", wsId, "members"] }),
}));

vi.mock("@multica/core/workspace-credentials/queries", () => ({
  workspaceCredentialListOptions: (wsId: string) => ({
    queryKey: ["workspaces", wsId, "credentials", "list"],
  }),
  useUpsertWorkspaceCredential: () => ({ mutateAsync: mockUpsert }),
  useDeleteWorkspaceCredential: () => ({ mutateAsync: mockDelete }),
  useRevealWorkspaceCredential: () => ({ mutateAsync: mockReveal }),
}));

vi.mock("@multica/core/paths", () => ({
  useCurrentWorkspace: () => ({ id: "workspace-1", name: "Acme", slug: "acme" }),
}));

vi.mock("@multica/core/permissions", () => ({
  useCurrentMember: () => ({ role: data.role, isLoading: false }),
}));

vi.mock("sonner", () => ({ toast: { success: toastSuccess, error: toastError } }));

import { WorkspaceCredentialsTab } from "./workspace-credentials";

const TEST_RESOURCES = {
  en: { common: enCommon, settings: enSettings, agents: enAgents },
};

function Wrapper({ children }: { children: ReactNode }) {
  return (
    <I18nProvider locale="en" resources={TEST_RESOURCES}>
      {children}
    </I18nProvider>
  );
}

function storedRow(key: string): CredentialRow {
  return { key, has_value: true, updated_at: "2026-08-14T00:00:00Z" };
}

describe("WorkspaceCredentialsTab", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    data.role = "owner";
    data.isLoading = false;
    data.isError = false;
    data.rows = [];
    mockUpsert.mockResolvedValue({});
    mockDelete.mockResolvedValue(undefined);
    mockReveal.mockResolvedValue({ key: "GITLAB_TOKEN", value: "glpat-secret" });
  });

  it("keeps a stored value masked until it is revealed one key at a time", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("GITLAB_TOKEN")];
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    expect(screen.getByText("GITLAB_TOKEN")).toBeInTheDocument();
    expect(screen.getByText("••••••••")).toBeInTheDocument();
    expect(screen.queryByDisplayValue("glpat-secret")).toBeNull();
    // Nothing reads a secret just because the page opened.
    expect(mockReveal).not.toHaveBeenCalled();

    const row = screen.getByText("GITLAB_TOKEN").closest("li") as HTMLElement;
    await user.click(within(row).getByRole("button", { name: "Show value" }));

    await waitFor(() => expect(mockReveal).toHaveBeenCalledWith("GITLAB_TOKEN"));
    expect(await screen.findByDisplayValue("glpat-secret")).toBeInTheDocument();

    await user.click(within(row).getByRole("button", { name: "Hide value" }));
    expect(screen.queryByDisplayValue("glpat-secret")).toBeNull();
  });

  it("reports a reveal that the server refuses", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("GITLAB_TOKEN")];
    mockReveal.mockRejectedValueOnce(new Error("Not allowed"));
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    const row = screen.getByText("GITLAB_TOKEN").closest("li") as HTMLElement;
    await user.click(within(row).getByRole("button", { name: "Show value" }));

    await waitFor(() => expect(toastError).toHaveBeenCalledWith("Not allowed"));
    expect(screen.getByText("••••••••")).toBeInTheDocument();
  });

  it("adds a credential and closes the draft only once the server has it", async () => {
    const user = userEvent.setup();
    let finish!: () => void;
    mockUpsert.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = () => resolve({});
        }),
    );
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    await user.click(screen.getByRole("button", { name: /Add credential/ }));
    await user.type(screen.getByLabelText("Name"), "GITLAB_TOKEN");
    await user.type(screen.getByLabelText("Value"), "glpat-secret");
    await user.click(within(screen.getByLabelText("Value").closest("li") as HTMLElement).getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockUpsert).toHaveBeenCalledWith({ key: "GITLAB_TOKEN", value: "glpat-secret" }),
    );
    // The draft stays on screen, locked, until the write lands.
    expect(screen.getByLabelText("Name")).toBeDisabled();

    finish();
    await waitFor(() => expect(screen.queryByLabelText("Name")).toBeNull());
    expect(toastSuccess).toHaveBeenCalledWith("Credential saved");
  });

  it("rejects a malformed name and a duplicate without calling the server", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("GITLAB_TOKEN")];
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    await user.click(screen.getByRole("button", { name: /Add credential/ }));
    await user.type(screen.getByLabelText("Name"), "1BAD");
    await user.type(screen.getByLabelText("Value"), "v");
    await user.click(within(screen.getByLabelText("Value").closest("li") as HTMLElement).getByRole("button", { name: "Save" }));
    expect(
      screen.getByText(
        "Use letters, digits, and underscores, starting with a letter or underscore.",
      ),
    ).toBeInTheDocument();

    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "GITLAB_TOKEN");
    await user.click(within(screen.getByLabelText("Value").closest("li") as HTMLElement).getByRole("button", { name: "Save" }));
    expect(
      screen.getByText("A credential with this name already exists."),
    ).toBeInTheDocument();

    expect(mockUpsert).not.toHaveBeenCalled();
  });

  it("replaces a value from an empty field rather than prefilling the old one", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("GITLAB_TOKEN")];
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    const row = screen.getByText("GITLAB_TOKEN").closest("li") as HTMLElement;
    await user.click(within(row).getByRole("button", { name: "Replace value" }));

    const value = screen.getByLabelText("Value");
    expect(value).toHaveValue("");
    expect(value).toHaveAttribute("type", "password");

    await user.type(value, "glpat-rotated");
    await user.click(within(screen.getByLabelText("Value").closest("li") as HTMLElement).getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockUpsert).toHaveBeenCalledWith({ key: "GITLAB_TOKEN", value: "glpat-rotated" }),
    );
    await waitFor(() => expect(screen.queryByLabelText("Value")).toBeNull());
  });

  it("keeps the typed value and reports the failure when a save is refused", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("GITLAB_TOKEN")];
    mockUpsert.mockRejectedValueOnce(new Error("Name is reserved"));
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    const row = screen.getByText("GITLAB_TOKEN").closest("li") as HTMLElement;
    await user.click(within(row).getByRole("button", { name: "Replace value" }));
    await user.type(screen.getByLabelText("Value"), "glpat-rotated");
    await user.click(within(screen.getByLabelText("Value").closest("li") as HTMLElement).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(toastError).toHaveBeenCalledWith("Name is reserved"));
    expect(screen.getByLabelText("Value")).toHaveValue("glpat-rotated");
  });

  it("removes a row only after the server confirms the delete", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("GITLAB_TOKEN")];
    const view = render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    await user.click(screen.getByRole("button", { name: "Delete" }));

    await waitFor(() => expect(mockDelete).toHaveBeenCalledWith("GITLAB_TOKEN"));
    // No optimistic removal: the row leaves when the refetched list says so.
    expect(screen.getByText("GITLAB_TOKEN")).toBeInTheDocument();

    data.rows = [];
    view.rerender(<WorkspaceCredentialsTab />);

    expect(screen.queryByText("GITLAB_TOKEN")).toBeNull();
    expect(screen.getByText("No credentials yet")).toBeInTheDocument();
  });

  it("shows a plain member why the page is closed to them", () => {
    data.role = "member";
    data.rows = [storedRow("GITLAB_TOKEN")];
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    expect(screen.getByRole("note")).toBeInTheDocument();
    expect(screen.queryByText("GITLAB_TOKEN")).toBeNull();
    expect(screen.queryByRole("button", { name: /Add credential/ })).toBeNull();
  });

  it("says so when the list cannot be read", () => {
    data.isError = true;
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    expect(screen.getByText("Couldn't load credentials")).toBeInTheDocument();
  });

  it("explains an empty workspace and the reserved names", () => {
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    expect(screen.getByText("No credentials yet")).toBeInTheDocument();
    expect(
      screen.getByText(/Variables added here are injected into agent processes/),
    ).toBeInTheDocument();
    expect(screen.getByText(/Names the agent runtime reserves/)).toBeInTheDocument();
  });

  it("stores the Chaoxing account and password as the two fixed credentials", async () => {
    const user = userEvent.setup();
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    await user.type(screen.getByLabelText("Account"), "cx-user");
    await user.type(screen.getByLabelText("Password"), "cx-pass");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockUpsert).toHaveBeenCalledWith({
        key: "CHAOXING_USERNAME",
        value: "cx-user",
      }),
    );
    expect(mockUpsert).toHaveBeenCalledWith({
      key: "CHAOXING_PASSWORD",
      value: "cx-pass",
    });
    // The typed plaintext leaves the screen once the server has both keys.
    await waitFor(() => expect(screen.getByLabelText("Account")).toHaveValue(""));
    expect(screen.getByLabelText("Password")).toHaveValue("");
    expect(toastSuccess).toHaveBeenCalledWith("Chaoxing sign-in saved");
  });

  it("refuses a Chaoxing save that leaves a never-stored field empty", async () => {
    const user = userEvent.setup();
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    await user.type(screen.getByLabelText("Account"), "cx-user");
    await user.click(screen.getByRole("button", { name: "Save" }));

    expect(
      screen.getByText("Enter the account and the password."),
    ).toBeInTheDocument();
    expect(mockUpsert).not.toHaveBeenCalled();
  });

  it("keeps a stored Chaoxing field when only the other one is typed", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("CHAOXING_USERNAME")];
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    // Half a pair is not a stored sign-in, so the form stays open.
    expect(screen.getByText("Not stored")).toBeInTheDocument();

    await user.type(screen.getByLabelText("Password"), "cx-pass");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockUpsert).toHaveBeenCalledWith({
        key: "CHAOXING_PASSWORD",
        value: "cx-pass",
      }),
    );
    // A blank field means "keep what is stored", never "write an empty value".
    expect(mockUpsert).toHaveBeenCalledTimes(1);
  });

  it("keeps the Chaoxing pair out of the generic list and clears both on demand", async () => {
    const user = userEvent.setup();
    data.rows = [
      storedRow("CHAOXING_USERNAME"),
      storedRow("CHAOXING_PASSWORD"),
      storedRow("GITLAB_TOKEN"),
    ];
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    expect(screen.queryByText("CHAOXING_USERNAME")).toBeNull();
    expect(screen.queryByText("CHAOXING_PASSWORD")).toBeNull();
    expect(screen.getByText("GITLAB_TOKEN")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Clear" }));

    await waitFor(() =>
      expect(mockDelete).toHaveBeenCalledWith("CHAOXING_USERNAME"),
    );
    expect(mockDelete).toHaveBeenCalledWith("CHAOXING_PASSWORD");
    expect(mockDelete).toHaveBeenCalledTimes(2);
  });

  it("shows the stored Chaoxing account and masks the password until it is revealed", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("CHAOXING_USERNAME"), storedRow("CHAOXING_PASSWORD")];
    mockReveal.mockImplementation((key: string) =>
      Promise.resolve({
        key,
        value: key === "CHAOXING_USERNAME" ? "cx-user" : "cx-pass",
      }),
    );
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    // The account is not a secret: it is read once and stays on screen.
    await waitFor(() =>
      expect(screen.getByLabelText("Account")).toHaveValue("cx-user"),
    );
    expect(mockReveal).toHaveBeenCalledWith("CHAOXING_USERNAME");
    // A stored pair is greyed out: only the replace control reopens it.
    expect(screen.getByLabelText("Account")).toBeDisabled();
    expect(screen.getByLabelText("Password")).toBeDisabled();
    // The password is never read just because the page opened.
    expect(screen.getByLabelText("Password")).toHaveValue("••••••••");
    expect(mockReveal).not.toHaveBeenCalledWith("CHAOXING_PASSWORD");

    await user.click(screen.getByRole("button", { name: "Show value" }));

    await waitFor(() =>
      expect(mockReveal).toHaveBeenCalledWith("CHAOXING_PASSWORD"),
    );
    expect(await screen.findByDisplayValue("cx-pass")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Hide value" }));
    expect(screen.queryByDisplayValue("cx-pass")).toBeNull();
  });

  it("replaces the stored Chaoxing pair from one edit of both fields", async () => {
    const user = userEvent.setup();
    data.rows = [storedRow("CHAOXING_USERNAME"), storedRow("CHAOXING_PASSWORD")];
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    // The pair is one setting: one status, one edit control, no typing yet.
    expect(screen.getByText("Stored")).toBeInTheDocument();
    expect(screen.queryByText("Not stored")).toBeNull();
    expect(screen.getAllByRole("button", { name: "Replace value" })).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Clear" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();

    await user.click(screen.getByRole("button", { name: "Replace value" }));
    // Editing shows what a generic credential row shows: save and cancel, and
    // no delete while a replacement is being typed.
    expect(screen.getByRole("button", { name: "Save" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Clear" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Replace value" })).toBeNull();
    // Replacing reopens both fields for typing.
    expect(screen.getByLabelText("Account")).toBeEnabled();
    expect(screen.getByLabelText("Password")).toBeEnabled();
    await user.type(screen.getByLabelText("Account"), "cx-next");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(mockUpsert).toHaveBeenCalledWith({
        key: "CHAOXING_USERNAME",
        value: "cx-next",
      }),
    );
    // The untouched password is never rewritten.
    expect(mockUpsert).toHaveBeenCalledTimes(1);
  });

  it("marks the Chaoxing pair as not stored until both keys exist", () => {
    render(<WorkspaceCredentialsTab />, { wrapper: Wrapper });

    expect(screen.getByText("Not stored")).toBeInTheDocument();
    expect(screen.queryByText("Stored")).toBeNull();
    // Nothing is stored, so there is nothing to reveal or replace yet.
    expect(screen.queryByRole("button", { name: "Show value" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Replace value" })).toBeNull();
    expect(screen.getByLabelText("Account")).toHaveValue("");
    expect(screen.getByLabelText("Password")).toHaveValue("");
  });
});
