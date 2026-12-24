import React from "react";
import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderWithI18n } from "../test/i18n";

const longRepoUrl =
  "https://github.com/multica-ai/a-very-long-repository-name-that-needs-a-tooltip";
const apiRepoUrl = "https://github.com/multica-ai/api";
const apiRepoDescription = "API and daemon runtime";
const webRepoUrl = "https://github.com/multica-ai/web";

vi.mock("@multica/core/auth", () => ({
  useAuthStore: Object.assign(
    (selector: (state: { user: { id: string } }) => unknown) =>
      selector({ user: { id: "user-1" } }),
    { getState: () => ({ user: { id: "user-1" } }) },
  ),
}));

vi.mock("@tanstack/react-query", () => ({
  useQuery: () => ({ data: [] }),
  // The modal now reads the runtime list to gate worktree mode, and
  // runtimeListOptions builds its descriptor with queryOptions.
  queryOptions: (options: unknown) => options,
}));

const createProjectMock = vi.hoisted(() => vi.fn().mockResolvedValue({ id: "p1" }));

// The access picker needs the signed-in creator when deriving draft members.
vi.mock("@multica/core/auth", () => ({
  useAuthStore: (selector: (state: { user: { id: string } }) => unknown) =>
    selector({ user: { id: "user-1" } }),
}));

vi.mock("@multica/core/projects/mutations", () => ({
  useCreateProject: () => ({ mutateAsync: createProjectMock }),
}));

vi.mock("@multica/core/projects", () => ({
  useProjectDraftStore: (selector: (state: unknown) => unknown) =>
    selector({
      draft: {
        title: "",
        description: "",
        status: "planned",
        priority: "medium",
        leadType: undefined,
        leadId: undefined,
        icon: undefined,
      },
      setDraft: vi.fn(),
      clearDraft: vi.fn(),
    }),
}));

vi.mock("@multica/core/hooks", () => ({
  useWorkspaceId: () => "workspace-1",
}));

vi.mock("@multica/core/auth", () => {
  const state = { user: { id: "user-1" } };
  return {
    useAuthStore: Object.assign(
      (selector: (s: typeof state) => unknown) => selector(state),
      { getState: () => state },
    ),
  };
});

vi.mock("@multica/core/paths", () => ({
  useCurrentWorkspace: () => ({
    id: "workspace-1",
    name: "Test Workspace",
    slug: "test-workspace",
    repos: [
      { url: longRepoUrl },
      { url: apiRepoUrl, description: apiRepoDescription },
      { url: webRepoUrl },
    ],
  }),
  useWorkspacePaths: () => ({
    projectDetail: (id: string) => `/test-workspace/projects/${id}`,
  }),
}));

vi.mock("@multica/core/workspace/queries", () => ({
  memberListOptions: () => ({ queryKey: ["members"], queryFn: vi.fn() }),
  agentListOptions: () => ({ queryKey: ["agents"], queryFn: vi.fn() }),
}));

vi.mock("@multica/core/workspace/hooks", () => ({
  useActorName: () => ({ getActorName: vi.fn() }),
}));

vi.mock("../navigation", () => ({
  useNavigation: () => ({ push: vi.fn() }),
}));

vi.mock("../editor", () => {
  // Exposes the imperative handle the modal actually calls on submit
  // (getMarkdown). A plain textarea ref makes every submit throw, which is
  // invisible until a test clicks Create Project.
  const ContentEditor = React.forwardRef<
    { getMarkdown: () => string },
    { placeholder?: string }
  >(({ placeholder }, ref) => {
    const inner = React.useRef<HTMLTextAreaElement>(null);
    React.useImperativeHandle(ref, () => ({
      getMarkdown: () => inner.current?.value ?? "",
    }));
    return <textarea ref={inner} placeholder={placeholder} />;
  });
  ContentEditor.displayName = "ContentEditor";

  return {
    ContentEditor,
    // Wires onSubmit to Enter the way the real editor does. Without it the
    // keyboard path into handleSubmit is untestable, and that path bypasses
    // the submit button's disabled state entirely.
    TitleEditor: ({
      placeholder,
      onChange,
      onSubmit,
    }: {
      placeholder?: string;
      onChange?: (value: string) => void;
      onSubmit?: () => void;
    }) => (
      <input
        placeholder={placeholder}
        onChange={(e) => onChange?.(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            onSubmit?.();
          }
        }}
      />
    ),
  };
});

vi.mock("../issues/components/priority-icon", () => ({
  PriorityIcon: () => <span data-testid="priority-icon" />,
}));

vi.mock("../common/actor-avatar", () => ({
  ActorAvatar: () => <span data-testid="actor-avatar" />,
}));

// Stub the date pickers so this test doesn't pull the real Calendar (and its
// buttonVariants import) into the modal's module graph; the pickers have their
// own test. The stubs render the placeholder label so the pills are assertable.
vi.mock("../projects/components/project-start-date-picker", () => ({
  ProjectStartDatePicker: () => <button type="button">Start date</button>,
}));

vi.mock("../projects/components/project-due-date-picker", () => ({
  ProjectDueDatePicker: () => <button type="button">Due date</button>,
}));

vi.mock("@multica/ui/components/ui/dialog", () => ({
  Dialog: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DialogContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

vi.mock("@multica/ui/components/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  DropdownMenuTrigger: ({ render }: { render: React.ReactNode }) => <>{render}</>,
  DropdownMenuContent: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  DropdownMenuGroup: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  DropdownMenuLabel: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  DropdownMenuItem: ({
    children,
    onClick,
  }: {
    children: React.ReactNode;
    onClick?: () => void;
  }) => (
    <button type="button" onClick={onClick}>
      {children}
    </button>
  ),
}));

vi.mock("@multica/ui/components/ui/popover", () => ({
  Popover: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  PopoverTrigger: ({ render }: { render: React.ReactNode }) => <>{render}</>,
  PopoverContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

vi.mock("@multica/ui/components/ui/tooltip", () => ({
  Tooltip: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipTrigger: ({ render }: { render: React.ReactNode }) => <>{render}</>,
  TooltipContent: ({ children }: { children: React.ReactNode }) => (
    <div role="tooltip">{children}</div>
  ),
}));

vi.mock("@multica/ui/components/ui/button", () => ({
  Button: ({
    children,
    disabled,
    onClick,
    type = "button",
  }: {
    children: React.ReactNode;
    disabled?: boolean;
    onClick?: () => void;
    type?: "button" | "submit" | "reset";
  }) => (
    <button type={type} disabled={disabled} onClick={onClick}>
      {children}
    </button>
  ),
}));

vi.mock("@multica/ui/components/common/emoji-picker", () => ({
  EmojiPicker: () => null,
}));

vi.mock("@multica/ui/lib/utils", () => ({
  cn: (...values: Array<string | false | null | undefined>) =>
    values.filter(Boolean).join(" "),
}));

vi.mock("sonner", () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
  },
}));

import { CreateProjectModal } from "./create-project";

describe("CreateProjectModal", () => {
  it("exposes full repository URLs in the repository picker", () => {
    render(<CreateProjectModal onClose={vi.fn()} />);

    // The Tooltip is the single reveal mechanism. A native `title` carrying the
    // same URL would stack a browser tooltip on top of it (MUL-4836).
    expect(screen.getByRole("tooltip", { name: longRepoUrl })).toBeInTheDocument();
    expect(screen.queryByTitle(longRepoUrl)).toBeNull();
  });

  it("shows a workspace repository description without copying it to the resource label", async () => {
    createProjectMock.mockClear();
    const user = userEvent.setup();
    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    expect(screen.getByText(apiRepoDescription)).toBeInTheDocument();

    await user.type(screen.getByPlaceholderText(/project title/i), "API delivery");
    await user.click(
      screen.getByRole("button", { name: (name) => name.includes(apiRepoUrl) }),
    );
    await user.click(screen.getByRole("button", { name: /^create project$/i }));

    expect(createProjectMock).toHaveBeenCalledTimes(1);
    const payload = createProjectMock.mock.calls[0]?.[0] as {
      resources?: Array<{
        resource_type: string;
        resource_ref: Record<string, unknown>;
      }>;
    };
    expect(payload.resources).toEqual([
      {
        resource_type: "github_repo",
        resource_ref: { url: apiRepoUrl },
      },
    ]);
  });

  it("reveals the start/due date pickers from the ⋯ overflow menu", async () => {
    const user = userEvent.setup();
    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    // Dates are collapsed behind the overflow by default (progressive disclosure).
    expect(screen.queryByRole("button", { name: "Start date" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Due date" })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Set start date/ }));
    expect(screen.getByRole("button", { name: "Start date" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Set due date/ }));
    expect(screen.getByRole("button", { name: "Due date" })).toBeInTheDocument();
  });

  // A project that tracks one delivery line has to be able to say so while it
  // is being created — otherwise its very first tasks leave the {{work_branch}}
  // and {{base_branch}} placeholders unresolved.
  it("attaches a selected repository with its work and base branches", async () => {
    createProjectMock.mockClear();
    const user = userEvent.setup();
    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    await user.type(screen.getByPlaceholderText(/project title/i), "Release 2026-09");
    await user.click(
      screen.getByRole("button", { name: (name) => name.includes(apiRepoUrl) }),
    );
    await user.type(screen.getByLabelText(/work branch/i), "release/2026-09");
    await user.type(screen.getByLabelText(/base branch/i), "main");
    await user.click(screen.getByRole("button", { name: /^create project$/i }));

    expect(createProjectMock).toHaveBeenCalledTimes(1);
    const payload = createProjectMock.mock.calls[0]?.[0] as {
      resources?: Array<{ resource_type: string; resource_ref: Record<string, unknown> }>;
    };
    expect(payload.resources).toEqual([
      {
        resource_type: "github_repo",
        resource_ref: {
          url: apiRepoUrl,
          work_branch: "release/2026-09",
          base_branch: "main",
        },
      },
    ]);
  });

  it("omits the branch keys for a repository selected without branches", async () => {
    createProjectMock.mockClear();
    const user = userEvent.setup();
    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    await user.type(screen.getByPlaceholderText(/project title/i), "Plain project");
    await user.click(
      screen.getByRole("button", { name: (name) => name.includes(apiRepoUrl) }),
    );
    await user.click(screen.getByRole("button", { name: /^create project$/i }));

    const payload = createProjectMock.mock.calls[0]?.[0] as {
      resources?: Array<{ resource_ref: Record<string, unknown> }>;
    };
    expect(payload.resources?.[0]?.resource_ref).toEqual({ url: apiRepoUrl });
  });

  // The submit gate checks every selected repo's branches, not only the one
  // being typed: the server accepts commit ids by design, so nothing downstream
  // would catch a rejected branch that reached the payload.
  it("refuses to create while a selected repo's branch is rejected", async () => {
    createProjectMock.mockClear();
    const user = userEvent.setup();
    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    await user.type(screen.getByPlaceholderText(/project title/i), "Bad branch");
    await user.click(
      screen.getByRole("button", { name: (name) => name.includes(apiRepoUrl) }),
    );
    await user.type(
      screen.getByLabelText(/work branch/i),
      "5e0b1cfa0a7d6a1a0f4b3f2e1d0c9b8a7f6e5d4c",
    );
    expect(screen.getByText(/commit, not a branch/i)).toBeTruthy();

    const create = screen.getByRole("button", {
      name: /^create project$/i,
    }) as HTMLButtonElement;
    expect(create.disabled).toBe(true);
    await user.click(create);
    expect(createProjectMock).not.toHaveBeenCalled();
  });

  // The same gate has to hold for the keyboard path — TitleEditor's onSubmit
  // calls handleSubmit directly, bypassing the button's disabled state.
  it("refuses on keyboard submit too, not just the disabled button", async () => {
    createProjectMock.mockClear();
    const user = userEvent.setup();
    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    await user.type(screen.getByPlaceholderText(/project title/i), "Bad branch");
    await user.click(
      screen.getByRole("button", { name: (name) => name.includes(apiRepoUrl) }),
    );
    await user.type(
      screen.getByLabelText(/work branch/i),
      "5e0b1cfa0a7d6a1a0f4b3f2e1d0c9b8a7f6e5d4c",
    );

    fireEvent.keyDown(screen.getByPlaceholderText(/project title/i), { key: "Enter" });
    expect(createProjectMock).not.toHaveBeenCalled();
  });

  // A project binds a repository already registered in the workspace; adding a
  // new one lives in Settings → Repositories, so the picker offers search only.
  it("does not offer a field to add a repository by URL", async () => {
    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    expect(
      screen.queryByPlaceholderText(/github\.com\/owner\/repo/i),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^add$/i })).not.toBeInTheDocument();
  });

  it("filters workspace repositories by search text", async () => {
    const user = userEvent.setup();

    renderWithI18n(<CreateProjectModal onClose={vi.fn()} />);

    const repoSearchInput = screen.getByRole("textbox", { name: "Search repositories..." });

    await user.type(repoSearchInput, "api");

    expect(
      screen.getByRole("button", { name: (name) => name.includes(apiRepoUrl) }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: (name) => name.includes(webRepoUrl) }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: (name) => name.includes(longRepoUrl) }),
    ).not.toBeInTheDocument();

    await user.clear(repoSearchInput);
    await user.type(repoSearchInput, "no-match");

    expect(screen.getByText("No repositories match your search.")).toBeInTheDocument();
  });
});
