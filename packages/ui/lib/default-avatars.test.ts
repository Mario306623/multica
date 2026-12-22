// @vitest-environment node

import { describe, expect, it } from "vitest";
import {
  AVATAR_FACE_IDS,
  AVATAR_MARK_IDS,
  DEFAULT_AVATAR_IDS,
  formatAvatarDefault,
  getDefaultAvatarDataUri,
  getDefaultAvatarSvg,
  parseAvatarDefault,
} from "./default-avatars";

describe("default avatar markers", () => {
  it("round-trips a known id through the marker format", () => {
    expect(parseAvatarDefault(formatAvatarDefault("rimo"))).toBe("rimo");
  });

  it("ignores non-default values", () => {
    expect(parseAvatarDefault("emoji:🦊")).toBeNull();
    expect(parseAvatarDefault("/uploads/a.png")).toBeNull();
    expect(parseAvatarDefault(null)).toBeNull();
    expect(parseAvatarDefault(undefined)).toBeNull();
    // A bare prefix with no id is not a usable avatar.
    expect(parseAvatarDefault("default:")).toBeNull();
  });

  it("builds a data URI only for known ids", () => {
    for (const id of DEFAULT_AVATAR_IDS) {
      const uri = getDefaultAvatarDataUri(id);
      expect(uri?.startsWith("data:image/svg+xml,")).toBe(true);
    }
    expect(getDefaultAvatarDataUri("nope")).toBeNull();
    expect(getDefaultAvatarSvg("nope")).toBeNull();
  });

  it("produces valid svg markup for every preset", () => {
    for (const id of DEFAULT_AVATAR_IDS) {
      const svg = getDefaultAvatarSvg(id)!;
      expect(svg.startsWith('<svg xmlns="http://www.w3.org/2000/svg"')).toBe(true);
      expect(svg.endsWith("</svg>")).toBe(true);
      expect(svg).toContain('<rect width="64" height="64"');
    }
  });

  it("gives every face a pair of eyes and keeps marks eye-free", () => {
    for (const id of AVATAR_FACE_IDS) {
      expect(getDefaultAvatarSvg(id)).toContain('fill="#3f3f46"><circle');
    }
    for (const id of AVATAR_MARK_IDS) {
      // Abstract workspace marks must not render as a face.
      expect(getDefaultAvatarSvg(id)).not.toContain('#3f3f46');
    }
  });
});
