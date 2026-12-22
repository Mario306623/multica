// @vitest-environment jsdom

import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../../locales/en/common.json";
import enSettings from "../../locales/en/settings.json";

const mockUpsert = vi.hoisted(() => vi.fn());
const mockDelete = vi.hoisted(() => vi.fn());
const mockReveal = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());

vi.mock("@multica/core/repo-credentials/queries", () => ({
  useUpsertWorkspaceRepoCredential: () => ({ mutateAsync: mockUpsert }),
  useDeleteWorkspaceRepoCredential: () => ({ mutateAsync: mockDelete }),
  useRevealWorkspaceRepoCredential: () => ({ mutateAsync: mockReveal }),
}));
vi.mock("sonner", () => ({ toast: { success: toastSuccess, error: toastError } }));

import { RepositoryCredentialDialog } from "./repository-credential-dialog";

const REPO_URL = "https://git.example.com/acme/api.git";
const TEST_RESOURCES = { en: { common: enCommon, settings: enSettings } };

function Wrapper({ children }: { children: ReactNode }) {
  return (
    <I18nProvider locale="en" resources={TEST_RESOURCES}>
      {children}
    </I18nProvider>
  );
}

function renderDialog(stored: boolean) {
  const onClose = vi.fn();
  render(
    <RepositoryCredentialDialog
      wsId="workspace-1"
      repoURL={REPO_URL}
      stored={stored}
      onClose={onClose}
    />,
    { wrapper: Wrapper },
  );
  return {
    onClose,
    dialog: screen.getByRole("dialog", { name: "Repository token" }),
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  mockUpsert.mockResolvedValue({});
  mockDelete.mockResolvedValue(undefined);
  mockReveal.mockResolvedValue({
    repo_identity: "git.example.com/acme/api",
    value: "glpat-secret",
  });
});

describe("RepositoryCredentialDialog", () => {
  it("keeps a stored token masked until it is revealed", async () => {
    const user = userEvent.setup();
    const { dialog } = renderDialog(true);

    expect(within(dialog).getByText("••••••••")).toBeInTheDocument();
    // Nothing reads a secret just because the dialog opened.
    expect(mockReveal).not.toHaveBeenCalled();

    await user.click(within(dialog).getByRole("button", { name: "Show token" }));

    await waitFor(() => expect(mockReveal).toHaveBeenCalledWith(REPO_URL));
    expect(await within(dialog).findByDisplayValue("glpat-secret")).toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Hide token" }));
    expect(within(dialog).queryByDisplayValue("glpat-secret")).toBeNull();
  });

  it("asks for a token when the repository has none", () => {
    const { dialog } = renderDialog(false);

    expect(within(dialog).getByLabelText("Token")).toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Show token" })).toBeNull();
    expect(within(dialog).getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("keeps the dialog and the typed token when saving fails", async () => {
    mockUpsert.mockRejectedValueOnce(new Error("boom"));
    const user = userEvent.setup();
    const { dialog, onClose } = renderDialog(false);

    await user.type(within(dialog).getByLabelText("Token"), "glpat-typed");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(toastError).toHaveBeenCalledWith("boom"));
    expect(onClose).not.toHaveBeenCalled();
    expect(within(dialog).getByLabelText("Token")).toHaveValue("glpat-typed");
  });

  it("deletes a token only once the server has removed it", async () => {
    const user = userEvent.setup();
    const { dialog, onClose } = renderDialog(true);

    await user.click(within(dialog).getByRole("button", { name: "Delete token" }));

    await waitFor(() => expect(mockDelete).toHaveBeenCalledWith(REPO_URL));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(toastSuccess).toHaveBeenCalledWith("Token deleted");
  });
});
