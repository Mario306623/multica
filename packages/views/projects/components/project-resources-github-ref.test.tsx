// @vitest-environment jsdom

import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { setApiInstance } from "@multica/core/api";
import type { ApiClient } from "@multica/core/api/client";
import { renderWithI18n } from "../../test/i18n";

const updateMock = vi.fn().mockResolvedValue({});
const createMock = vi.fn().mockResolvedValue({});
const deleteHookMock = vi.fn();

const PINNED = {
  id: "res-1",
  project_id: "p1",
  workspace_id: "workspace-1",
  resource_type: "github_repo",
  // The pipeline branches the {{work_branch}} / {{base_branch}} placeholders
  // resolve against. The checkout ref (resource_ref.ref) is not edited in this
  // panel any more — it stays available via the CLI — so the row's only chip
  // is the work/base branch editor.
  resource_ref: {
    url: "https://github.com/multica-ai/multica",
    work_branch: "release/2026-09",
    base_branch: "main",
  },
  label: "Release line",
  position: 0,
  created_at: "2026-09-19T00:00:00Z",
  created_by: "u1",
};

const AVAILABLE_REPO = {
  url: "https://github.com/multica-ai/api",
  description: "API and daemon runtime",
};

const ATTACHABLE_REPO = {
  url: "https://github.com/multica-ai/daemon",
  description: "Background task runner",
};

const PINNED_REPO = {
  url: "https://github.com/multica-ai/multica",
  description: "The main monorepo",
};

// The common case: a repository with no pipeline branches set yet, so its
// workflow placeholders stay unresolved and its step cannot be dispatched.
const PLAIN = {
  id: "res-2",
  project_id: "p1",
  workspace_id: "workspace-1",
  resource_type: "github_repo",
  resource_ref: { url: AVAILABLE_REPO.url },
  label: null,
  position: 1,
  created_at: "2026-09-19T00:00:00Z",
  created_by: "u1",
};

// The project attaches at most one github_repo now, so the default fixture
// keeps two rows only for the tests that need multiple rows to exist (they are
// legacy data the UI still renders). Tests that open the Add-repository panel
// reset the list to none first — a second repo cannot be added while one is
// attached.
const resourceState = vi.hoisted(() => ({ current: null as unknown[] | null }));

vi.mock("@tanstack/react-query", async (importOriginal) => ({
  ...await importOriginal<typeof import("@tanstack/react-query")>(),
  useQuery: (options: { queryKey?: unknown[] }) => {
    const key = options?.queryKey?.[0];
    if (key === "project-resources") return { data: resourceState.current ?? [] };
    return { data: [] };
  },
  queryOptions: (options: unknown) => options,
}));

vi.mock("@multica/core/projects", () => ({
  projectResourcesOptions: () => ({ queryKey: ["project-resources"], queryFn: vi.fn() }),
  useCreateProjectResource: () => ({ mutateAsync: createMock, isPending: false }),
  useUpdateProjectResource: () => ({ mutateAsync: updateMock }),
  useDeleteProjectResource: (...args: unknown[]) => deleteHookMock(...args),
}));

vi.mock("@multica/core/config", () => ({
  useConfigStore: (selector: (state: { localWorktreeSupported: boolean }) => unknown) =>
    selector({ localWorktreeSupported: true }),
}));
vi.mock("@multica/core/runtimes", () => ({
  runtimeListOptions: () => ({ queryKey: ["runtimes"], queryFn: vi.fn() }),
  runtimeAdvertisesLocalWorktree: () => true,
}));
vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "workspace-1" }));
vi.mock("@multica/core/paths", () => ({
  useCurrentWorkspace: () => ({
    id: "workspace-1",
    slug: "ws",
    repos: [AVAILABLE_REPO, ATTACHABLE_REPO, PINNED_REPO],
  }),
}));
vi.mock("../../platform/local-directory", () => ({
  isDesktopShell: () => false,
  pickDirectory: vi.fn(),
  validateLocalDirectory: vi.fn(),
}));
vi.mock("../../platform/use-local-daemon-status", () => ({
  useLocalDaemonStatus: () => ({ daemonId: null, deviceName: null, running: false }),
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
const clipboard = vi.hoisted(() => ({ copyText: vi.fn() }));
vi.mock("@multica/ui/lib/clipboard", () => clipboard);

import { ProjectResourcesSection } from "./project-resources-section";

async function openRepoPanel() {
  fireEvent.click(screen.getByRole("button", { name: "Add" }));
  fireEvent.click(await screen.findByRole("menuitem", { name: /^GitHub repository/ }));
  await screen.findByLabelText(/paste a github url/i);
}

/** Attaching is only offered when the project has no repository yet. */
function renderWithNoRepo() {
  resourceState.current = [];
  renderWithI18n(<ProjectResourcesSection projectId="p1" />);
}

describe("ProjectResourcesSection — github_repo pipeline branches", () => {
  beforeEach(() => {
    updateMock.mockClear();
    createMock.mockClear();
    resourceState.current = [PINNED, PLAIN];
    deleteHookMock.mockReset().mockReturnValue({ mutateAsync: vi.fn(), isPending: false });
  });

  it.each(["success", "failure"])("prevents duplicate deletes per row and releases pending state on %s", async (outcome) => {
    const actual = await vi.importActual<typeof import("@multica/core/projects")>("@multica/core/projects");
    deleteHookMock.mockImplementation(actual.useDeleteProjectResource);
    let resolveFirst!: () => void;
    let rejectFirst!: (error: Error) => void;
    let resolveSecond!: () => void;
    const first = new Promise<void>((resolve, reject) => {
      resolveFirst = resolve;
      rejectFirst = reject;
    });
    const second = new Promise<void>((resolve) => { resolveSecond = resolve; });
    const remove = vi.fn().mockReturnValueOnce(first).mockReturnValueOnce(second);
    setApiInstance({ deleteProjectResource: remove } as unknown as ApiClient);
    const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
    try {
      renderWithI18n(
        <QueryClientProvider client={qc}>
          <ProjectResourcesSection projectId="p1" />
        </QueryClientProvider>,
      );
      const [firstButton, secondButton] = screen.getAllByRole("button", { name: /^actions for/i });
      const removeFrom = async (trigger: HTMLElement) => {
        fireEvent.click(trigger);
        fireEvent.click(await screen.findByRole("menuitem", { name: /remove/i }));
      };
      await removeFrom(firstButton!);
      await waitFor(() => expect(firstButton).toBeDisabled());
      expect(firstButton).toHaveAttribute("aria-busy", "true");
      expect(secondButton).toBeEnabled();
      fireEvent.click(firstButton!);
      expect(screen.queryByRole("menuitem", { name: /remove/i })).toBeNull();
      expect(remove).toHaveBeenCalledTimes(1);

      await removeFrom(secondButton!);
      await waitFor(() => expect(secondButton).toBeDisabled());
      expect(remove).toHaveBeenCalledTimes(2);
      await act(async () => {
        if (outcome === "success") resolveFirst();
        else rejectFirst(new Error("Delete failed"));
      });
      await waitFor(() => expect(firstButton).toBeEnabled());
      expect(secondButton).toBeDisabled();
      await act(async () => { resolveSecond(); });
      await waitFor(() => expect(secondButton).toBeEnabled());
    } finally {
      resolveFirst();
      resolveSecond();
      qc.clear();
    }
  });

  it("lists the repositories read-only, with nothing to add, remove or change", () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" readOnly />);
    expect(screen.getByText("Release line")).toBeTruthy();
    // The branches stay visible as plain text but are not an editable button.
    expect(screen.getByText(/release\/2026-09/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Add" })).toBeNull();
    expect(screen.queryByRole("button", { name: /^actions for/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /release\/2026-09/ })).toBeNull();
  });

  it("shows the pipeline branches beside a repo that has a custom label", () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);
    expect(screen.getByText("Release line")).toBeTruthy();
    // The chip carries the work → base pair the workflow resolves against.
    expect(screen.getByRole("button", { name: /release\/2026-09/ })).toBeTruthy();
    expect(screen.queryByText(PINNED_REPO.description)).toBeNull();
  });

  it("shows a live workspace repository description and keeps it out of the attached resource label", () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);
    // PLAIN has no label of its own, so it shows the short name plus the live
    // workspace description — never copying that description into the label.
    expect(screen.getAllByText("multica-ai/api")).not.toHaveLength(0);
    expect(screen.getByText(AVAILABLE_REPO.description)).toBeTruthy();
    expect(PLAIN.label).toBeNull();
  });

  it("picking a workspace repository fills the form, then attaches it", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    expect(screen.getByText(ATTACHABLE_REPO.description)).toBeTruthy();
    // Selecting a result fills the attach form rather than saving immediately,
    // so the pipeline branches can be set alongside the URL.
    fireEvent.click(
      screen.getByRole("button", { name: /multica-ai\/daemon/i }),
    );
    expect(createMock).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: /^add multica-ai\//i }));

    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url: ATTACHABLE_REPO.url },
    });
  });

  it("saves new branches while preserving the rest of the stored ref", async () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);

    fireEvent.click(screen.getByRole("button", { name: /release\/2026-09/ }));
    const work = screen.getByLabelText(/work branch/i);
    fireEvent.change(work, { target: { value: "release/2026-10" } });
    fireEvent.click(screen.getByRole("button", { name: /^save$/i }));

    await waitFor(() => expect(updateMock).toHaveBeenCalledTimes(1));
    const payload = updateMock.mock.calls[0]?.[0] as {
      resourceId: string;
      data: { resource_ref: Record<string, unknown> };
    };
    expect(payload.resourceId).toBe("res-1");
    // The URL must ride along: the server replaces the whole ref rather than
    // deep-merging, so an edit that sends only branches is a 400 at best and
    // drops the repository at worst. The untouched base branch survives.
    expect(payload.data.resource_ref).toEqual({
      url: "https://github.com/multica-ai/multica",
      work_branch: "release/2026-10",
      base_branch: "main",
    });
  });

  it("clearing both branches drops their keys so the placeholders stay unresolved", async () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);

    fireEvent.click(screen.getByRole("button", { name: /release\/2026-09/ }));
    fireEvent.change(screen.getByLabelText(/work branch/i), { target: { value: "" } });
    fireEvent.change(screen.getByLabelText(/base branch/i), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: /^save$/i }));

    await waitFor(() => expect(updateMock).toHaveBeenCalledTimes(1));
    const payload = updateMock.mock.calls[0]?.[0] as {
      data: { resource_ref: Record<string, unknown> };
    };
    expect(payload.data.resource_ref).toEqual({
      url: "https://github.com/multica-ai/multica",
      work_branch: undefined,
      base_branch: undefined,
    });
  });

  it("refuses to save a branch git could never resolve", async () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);

    fireEvent.click(screen.getByRole("button", { name: /release\/2026-09/ }));
    fireEvent.change(screen.getByLabelText(/work branch/i), {
      target: { value: "main..dev" },
    });

    const save = screen.getByRole("button", { name: /^save$/i }) as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect(screen.getByText(/not a valid branch name/i)).toBeTruthy();
    fireEvent.click(save);
    expect(updateMock).not.toHaveBeenCalled();
  });

  it("attaches a repo with the work branch typed alongside its URL", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    fireEvent.change(screen.getByLabelText(/paste a github url/i), {
      target: { value: "https://github.com/multica-ai/other" },
    });
    fireEvent.change(screen.getByLabelText(/work branch/i), {
      target: { value: "develop" },
    });
    fireEvent.click(screen.getByRole("button", { name: /^add multica-ai\//i }));

    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url: "https://github.com/multica-ai/other", work_branch: "develop" },
    });
  });

  // The server accepts scp-like `[user@]host:path`, and SSH host aliases for
  // multiple git accounts are written exactly that way, so the field has to
  // treat them as addresses rather than as search terms.
  it.each([
    ["an SSH host alias", "github-work:team/repo.git"],
    ["a user@host address on another server", "alice@git.example.com:team/repo.git"],
  ])("offers to add %s that is not in the workspace list", async (_label, address) => {
    renderWithNoRepo();
    await openRepoPanel();
    const input = screen.getByLabelText(/paste a github url/i);
    fireEvent.change(input, { target: { value: address } });

    expect(screen.getByRole("button", { name: `Add ${address}` })).toBeTruthy();
    fireEvent.keyDown(input, { key: "Enter" });

    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url: address },
    });
  });

  it.each(["multica", "agent sdk"])("keeps %j a search rather than an address", async (term) => {
    renderWithNoRepo();
    await openRepoPanel();
    const input = screen.getByLabelText(/paste a github url/i);
    fireEvent.change(input, { target: { value: term } });

    expect(screen.queryByRole("button", { name: `Add ${term}` })).toBeNull();
    // A search term never turns the entry into an attach form, so no branch
    // fields appear.
    expect(screen.queryByLabelText(/work branch/i)).toBeNull();
    fireEvent.keyDown(input, { key: "Enter" });
    expect(createMock).not.toHaveBeenCalled();
  });

  it("stores the clone half of a pasted GitHub URL and leaves the branch out", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    // What someone copies out of the address bar when browsing a branch.
    // Stored whole, this is a clone URL that does not exist; the trailing
    // branch is not captured into a checkout ref any more — the pipeline
    // branches are entered explicitly.
    fireEvent.change(screen.getByLabelText(/paste a github url/i), {
      target: { value: "https://github.com/multica-ai/other/tree/release%2F%E4%B8%AD%E6%96%87?tab=readme-ov-file#readme" },
    });

    const urlInput = screen.getByLabelText(/paste a github url/i) as HTMLInputElement;
    expect(urlInput.value).toBe("https://github.com/multica-ai/other");
    expect((screen.getByLabelText(/work branch/i) as HTMLInputElement).value).toBe("");

    fireEvent.click(screen.getByRole("button", { name: /^add multica-ai\//i }));
    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url: "https://github.com/multica-ai/other" },
    });
  });

  // Regression: the URL used to be normalised only while the branch field was
  // empty, so a SECOND pasted browse URL went in whole as the clone URL. The
  // pipeline branches are a separate field, so pasting never pollutes them.
  it("normalises a pasted browse URL even when a work branch is already filled in", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    const urlInput = () => screen.getByLabelText(/paste a github url/i) as HTMLInputElement;
    const workInput = () => screen.getByLabelText(/work branch/i) as HTMLInputElement;

    fireEvent.change(urlInput(), {
      target: { value: "https://github.com/multica-ai/one/tree/release/2026-09" },
    });
    expect(urlInput().value).toBe("https://github.com/multica-ai/one");
    fireEvent.change(workInput(), { target: { value: "beta" } });

    fireEvent.change(urlInput(), {
      target: { value: "https://github.com/multica-ai/two/tree/main" },
    });
    expect(urlInput().value).toBe("https://github.com/multica-ai/two");
    expect(workInput().value).toBe("beta");

    fireEvent.click(screen.getByRole("button", { name: /^add multica-ai\//i }));
    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url: "https://github.com/multica-ai/two", work_branch: "beta" },
    });
  });

  it.each([
    "https://github.com/multica-ai/one.git",
    "https://github.com/multica-ai/two",
    "git@github.com:multica-ai/two.git",
  ])("replaces a browse URL with the plain clone address %s", async (url) => {
    renderWithNoRepo();
    await openRepoPanel();
    const input = screen.getByLabelText(/paste a github url/i);
    fireEvent.change(input, {
      target: { value: "https://github.com/multica-ai/one/tree/release/2026-09" },
    });
    expect((screen.getByLabelText(/paste a github url/i) as HTMLInputElement).value).toBe(
      "https://github.com/multica-ai/one",
    );

    fireEvent.change(input, { target: { value: url } });
    expect((screen.getByLabelText(/paste a github url/i) as HTMLInputElement).value).toBe(url);
    fireEvent.keyDown(input, { key: "Enter" });

    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url },
    });
  });

  it("omits the branch keys entirely when the fields are left empty", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    fireEvent.change(screen.getByLabelText(/paste a github url/i), {
      target: { value: "https://github.com/multica-ai/other" },
    });
    fireEvent.click(screen.getByRole("button", { name: /^add multica-ai\//i }));

    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url: "https://github.com/multica-ai/other" },
    });
  });

  it("blocks attaching when a branch is invalid, without touching the URL field", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    fireEvent.change(screen.getByLabelText(/paste a github url/i), {
      target: { value: "https://github.com/multica-ai/other" },
    });
    fireEvent.change(screen.getByLabelText(/work branch/i), {
      target: { value: "bad ref" },
    });

    const add = screen.getByRole("button", { name: /^add multica-ai\//i }) as HTMLButtonElement;
    expect(add.disabled).toBe(true);
    fireEvent.click(add);
    expect(createMock).not.toHaveBeenCalled();
  });

  // An unpinned repository says so rather than showing nothing, which reads
  // the same as the setting never having existed.
  it("says 'Branches not set' when neither branch is configured, rather than showing nothing", () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);

    const pinnedRow = screen.getByText("Release line").closest("[data-resource-row]") as HTMLElement;
    expect(within(pinnedRow).getByText(/release\/2026-09/)).toBeTruthy();
    expect(within(pinnedRow).queryByText(/branches not set/i)).toBeNull();

    const plainRow = screen.getAllByText("multica-ai/api")[0]?.closest("[data-resource-row]") as HTMLElement;
    expect(within(plainRow).getByText(/branches not set/i)).toBeTruthy();
    expect(within(plainRow).queryByText(/release\/2026-09/)).toBeNull();
  });

  // The field asks for a branch because a pinned work branch is also where
  // changes land, and a bare commit has nothing to merge back into. Only a
  // full-length object id is refused — `v1.2.3` is a legal branch name, so the
  // rest cannot be told apart without asking the remote.
  it("declines a pasted commit id and points at the per-task escape hatch", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    fireEvent.change(screen.getByLabelText(/paste a github url/i), {
      target: { value: "https://github.com/multica-ai/other" },
    });
    fireEvent.change(screen.getByLabelText(/work branch/i), {
      target: { value: "5e0b1cfa0a7d6a1a0f4b3f2e1d0c9b8a7f6e5d4c" },
    });

    const add = screen.getByRole("button", { name: /^add multica-ai\//i }) as HTMLButtonElement;
    expect(add.disabled).toBe(true);
    expect(screen.getByText(/commit, not a branch/i)).toBeTruthy();
    expect(screen.getByText(/--ref/)).toBeTruthy();
    expect(createMock).not.toHaveBeenCalled();
  });

  it("still accepts a tag-shaped name — it could be a branch, and only the remote knows", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    fireEvent.change(screen.getByLabelText(/paste a github url/i), {
      target: { value: "https://github.com/multica-ai/other" },
    });
    fireEvent.change(screen.getByLabelText(/work branch/i), {
      target: { value: "v1.4.0" },
    });
    fireEvent.click(screen.getByRole("button", { name: /^add multica-ai\//i }));

    await waitFor(() => expect(createMock).toHaveBeenCalledTimes(1));
    expect(createMock.mock.calls[0]?.[0]).toEqual({
      resource_type: "github_repo",
      resource_ref: { url: "https://github.com/multica-ai/other", work_branch: "v1.4.0" },
    });
  });

  it("keeps the branch editor open with the server's reason when a save is rejected", async () => {
    updateMock.mockRejectedValueOnce(new Error("branch is not reachable"));
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);

    fireEvent.click(screen.getByRole("button", { name: /release\/2026-09/ }));
    fireEvent.change(screen.getByLabelText(/work branch/i), {
      target: { value: "release/2026-10" },
    });
    fireEvent.click(screen.getByRole("button", { name: /^save$/i }));

    expect(await screen.findByText("branch is not reachable")).toBeTruthy();
    expect((screen.getByLabelText(/work branch/i) as HTMLInputElement).value).toBe(
      "release/2026-10",
    );
  });

  // One field serves both search and paste; only a URL turns it into an
  // attach form, so a search term never offers to attach itself.
  it("filters workspace repositories for a search term without offering to attach it", async () => {
    renderWithNoRepo();
    await openRepoPanel();
    fireEvent.change(screen.getByLabelText(/paste a github url/i), {
      target: { value: "daemon" },
    });

    expect(screen.getByRole("button", { name: /multica-ai\/daemon/i })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^multica-ai\/api/i })).toBeNull();
    expect(screen.queryByLabelText(/work branch/i)).toBeNull();
  });

  it("copies a repository's URL from its row menu", async () => {
    clipboard.copyText.mockResolvedValue(true);
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);
    fireEvent.click(screen.getByRole("button", { name: "Actions for Release line" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Copy URL" }));
    await waitFor(() => expect(clipboard.copyText).toHaveBeenCalledWith("https://github.com/multica-ai/multica"));
  });

  // A project carries a single repository, so a second add is blocked the same
  // way the one-folder-per-machine rule blocks a second folder — replace means
  // remove, then add.
  it("blocks adding a second repository when one is already attached", async () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    const item = await screen.findByRole("menuitem", { name: /^GitHub repository/ });
    expect(item.getAttribute("aria-disabled")).toBe("true");
    expect(item.textContent).toContain("One repository per project");
  });

  // Picking a folder needs this machine's daemon, so web keeps the entry and
  // says where it works instead.
  it("tells web that folders are added from the desktop app", async () => {
    renderWithI18n(<ProjectResourcesSection projectId="p1" />);
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    const item = await screen.findByRole("menuitem", { name: /^Local folder/ });
    expect(item.getAttribute("aria-disabled")).toBe("true");
    expect(item.textContent).toContain("Only in the desktop app");
  });
});
