import { describe, expect, it, vi } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@multica/core/i18n/react";
import enProjects from "../../locales/en/projects.json";
import enIssues from "../../locales/en/issues.json";
import { ProjectPicker } from "./project-picker";
import { PillButton } from "../../common/pill-button";

vi.mock("@tanstack/react-query", () => ({
  useQuery: () => ({
    data: [
      { id: "project-1", title: "Launch Command Center", icon: null },
      { id: "project-2", title: "Mobile Web", icon: null },
      // The viewer's (user-1) own personal space plus another member's, which
      // must stay invisible.
      { id: "personal-1", title: "我的空间", icon: null, personal_owner_id: "user-1" },
      { id: "personal-2", title: "我的空间", icon: null, personal_owner_id: "user-2" },
    ],
  }),
}));

vi.mock("@multica/core/hooks", () => ({
  useWorkspaceId: () => "workspace-1",
}));

vi.mock("@multica/core/projects/queries", () => ({
  projectListOptions: () => ({ queryKey: ["projects"] }),
}));

vi.mock("./project-icon", () => ({
  ProjectIcon: () => <span data-testid="project-icon" />,
}));

vi.mock("@multica/core/auth", () => ({
  useAuthStore: (selector: (state: { user: { id: string } }) => unknown) =>
    selector({ user: { id: "user-1" } }),
}));

function withI18n(children: React.ReactNode) {
  return (
    <I18nProvider locale="en" resources={{ en: { projects: enProjects, issues: enIssues } }}>
      {children}
    </I18nProvider>
  );
}

// Real PropertyPicker (Popover) — do not mock it: clearing now lives inside
// the popover, so the tests have to actually open it.
function renderPicker(props: Partial<React.ComponentProps<typeof ProjectPicker>> = {}) {
  return render(
    withI18n(
      <ProjectPicker
        projectId="project-1"
        onUpdate={props.onUpdate ?? vi.fn()}
        triggerRender={<PillButton />}
        {...props}
      />,
    ),
  );
}

const SEARCH_PLACEHOLDER = "Search projects...";

describe("ProjectPicker", () => {
  it("renders the trigger alone — the pill carries no inline clear control", () => {
    // Regression: the clear × used to be an absolutely-positioned sibling
    // overlaying the trigger, and only the picker's own default trigger
    // reserved right padding for it. Every caller passing `triggerRender`
    // (create dialog pill, table cell, autopilot card) had the × painted on
    // top of the project name. Clearing belongs in the popover instead, which
    // is also where the other property pickers put it.
    renderPicker();

    expect(screen.getAllByRole("button")).toHaveLength(1);
    expect(screen.getByRole("button", { name: /launch command center/i })).toBeInTheDocument();
  });

  it("lists real projects and no No-project row", async () => {
    // Clearing to "no project" is gone: a project-less issue lands in a personal
    // space instead, so the picker only offers real projects.
    const user = userEvent.setup();
    renderPicker();
    await user.click(screen.getByRole("button", { name: /launch command center/i }));
    await screen.findByPlaceholderText(SEARCH_PLACEHOLDER);

    expect(screen.queryByRole("button", { name: /no project/i })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /mobile web/i })).toBeInTheDocument();
  });

  it("offers the viewer's own personal space first, under its localized label", async () => {
    const user = userEvent.setup();
    const onUpdate = vi.fn();
    renderPicker({ projectId: null, onUpdate });
    await user.click(screen.getByRole("button", { name: /select project/i }));
    await screen.findByPlaceholderText(SEARCH_PLACEHOLDER);

    const rows = Array.from(document.querySelectorAll<HTMLButtonElement>("button[data-picker-item]"));
    // personalSpaceFirst pins "My Space" to the head, and the row shows the
    // i18n label rather than the title stored at creation.
    const ownRow = rows[0]!;
    expect(ownRow.textContent).toBe("My Space");
    expect(rows.some((row) => row.textContent.includes("user-2"))).toBe(false);

    await user.click(ownRow);
    expect(onUpdate).toHaveBeenCalledWith({ project_id: "personal-1" });
  });

  it("shows the select-project placeholder on an unset trigger", async () => {
    renderPicker({ projectId: null });

    expect(screen.getByRole("button", { name: /select project/i })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /no project/i })).not.toBeInTheDocument();
  });

  it("assigns a project from the list when none is set", async () => {
    const user = userEvent.setup();
    const onUpdate = vi.fn();

    renderPicker({ projectId: null, onUpdate });
    await user.click(screen.getByRole("button", { name: /select project/i }));
    await user.click(await screen.findByRole("button", { name: /mobile web/i }));

    expect(onUpdate).toHaveBeenCalledWith({ project_id: "project-2" });
  });

  it("shows a truncated project name on keyboard focus, not a fitting one", async () => {
    const user = userEvent.setup();
    renderPicker();
    await user.click(screen.getByRole("button", { name: /launch command center/i }));
    await screen.findByPlaceholderText(SEARCH_PLACEHOLDER);
    const rows = Array.from(document.querySelectorAll<HTMLButtonElement>("button[data-picker-item]"));
    const longRow = rows.find((row) => row.textContent === "Launch Command Center")!;
    const shortRow = rows.find((row) => row.textContent === "Mobile Web")!;

    // jsdom has no layout: clip the long row's label the way `truncate` would.
    const label = within(longRow).getByText("Launch Command Center");
    label.style.overflowX = "hidden";
    Object.defineProperties(label, {
      scrollWidth: { configurable: true, value: 240 },
      clientWidth: { configurable: true, value: 120 },
    });

    await act(async () => {
      shortRow.focus();
    });
    expect(document.querySelector("[data-slot='tooltip-content']")).toBeNull();

    await act(async () => {
      longRow.focus();
    });
    expect(document.querySelector("[data-slot='tooltip-content']")).toHaveTextContent(
      "Launch Command Center",
    );
  });

  it("locks every mutation path when disabled", async () => {
    // Regression (MUL-5150): a keyboard user could Tab to the inline clear
    // button and detach the project while a chat send was in flight,
    // retargeting the lazily-created session. With clearing moved into the
    // popover, `disabled` has a single path to close — the popover.
    const user = userEvent.setup();
    const onUpdate = vi.fn();

    const { unmount } = render(
      withI18n(<ProjectPicker projectId="project-1" onUpdate={onUpdate} disabled />),
    );

    const trigger = screen.getByRole("button", { name: /launch command center/i });
    expect(trigger).toBeDisabled();

    await user.click(trigger);
    expect(screen.queryByPlaceholderText(SEARCH_PLACEHOLDER)).not.toBeInTheDocument();
    expect(onUpdate).not.toHaveBeenCalled();

    // The lock also wins over a controlled `open` — a caller that freezes the
    // picker mid-send cannot leave it hanging open with a live clear row.
    unmount();
    render(withI18n(<ProjectPicker projectId="project-1" onUpdate={onUpdate} disabled open />));
    expect(screen.queryByPlaceholderText(SEARCH_PLACEHOLDER)).not.toBeInTheDocument();
    expect(onUpdate).not.toHaveBeenCalled();
  });
});
