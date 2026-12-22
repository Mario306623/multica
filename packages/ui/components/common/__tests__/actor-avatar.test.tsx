import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ActorAvatar } from "../actor-avatar";

afterEach(cleanup);

function avatarOf(ui: React.ReactElement) {
  const { container } = render(ui);
  return container.querySelector<HTMLElement>('[data-slot="avatar"]')!;
}

describe("ActorAvatar shape", () => {
  it("takes the theme's avatar radius", () => {
    const avatar = avatarOf(<ActorAvatar name="Ada" initials="A" />);
    expect(avatar.classList).toContain("rounded-avatar");
    expect(avatar.classList).not.toContain("rounded-full");
  });

  it("ignores a call-site radius", () => {
    const avatar = avatarOf(
      <ActorAvatar name="Ada" initials="A" className="rounded-md rounded-full" />,
    );
    expect(avatar.classList).toContain("rounded-avatar");
    expect(avatar.classList).not.toContain("rounded-md");
    expect(avatar.classList).not.toContain("rounded-full");
  });

  it("fills a system avatar with the mark's tile colour", () => {
    const avatar = avatarOf(<ActorAvatar name="Multica" initials="M" isSystem />);
    expect(avatar.classList).toContain("bg-multica-ink");
    expect(avatar.classList).not.toContain("bg-muted");
  });

  // A `default:<id>` avatar renders as an inline SVG image so it takes the
  // theme's shape like an upload, instead of falling back to initials.
  it("renders a default avatar as an inline SVG image", () => {
    const { container } = render(
      <ActorAvatar name="Ada" initials="A" avatarUrl="default:rimo" />,
    );
    const img = container.querySelector("img")!;
    const src = img.getAttribute("src") ?? "";
    expect(src.startsWith("data:image/svg+xml,")).toBe(true);
    // The SVG markup is URL-encoded into the data URI.
    expect(src).toContain("%3Csvg");
    expect(
      avatarOf(<ActorAvatar name="Ada" initials="A" avatarUrl="default:rimo" />).classList,
    ).not.toContain("bg-muted");
  });

  it("falls back to initials for an unknown default id", () => {
    const avatar = avatarOf(<ActorAvatar name="Ada" initials="A" avatarUrl="default:nope" />);
    expect(avatar.textContent).toBe("A");
  });
});
