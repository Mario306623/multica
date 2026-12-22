/**
 * Built-in "default" avatars: curated families users can pick instead of
 * uploading an image or choosing an emoji. They share the `avatar_url` column
 * with emoji avatars through a private `default:<id>` marker (mirror of the
 * `emoji:` prefix in ./avatar-emoji.ts), so the whole upload/persist/render
 * chain is unchanged for callers.
 *
 * Two families exist because the subjects differ:
 *   - {@link AVATAR_FACE_IDS}: cartoon faces for people-shaped actors
 *     (members, agents, squads).
 *   - {@link AVATAR_MARK_IDS}: abstract logo-like marks for workspaces, which
 *     are not people and would look wrong wearing a face.
 *
 * Each avatar is generated into a self-contained SVG string on a 64x64 grid.
 * Rendering turns it into a `data:image/svg+xml` URI so it flows through the
 * same `<img>` path as an uploaded image, keeping the theme's `--avatar-radius`
 * shape applied. Every shape is drawn symmetric about x=32 so a circular crop
 * reads centred rather than pushed to one side.
 */

const AVATAR_DEFAULT_PREFIX = "default:";

type HairStyle =
  | "short"
  | "bun"
  | "curls"
  | "cap"
  | "beanie"
  | "spiky"
  | "afro"
  | "long"
  | "bob"
  | "bald"
  | "fring"
  | "buns";

type Mouth = "smile" | "grin" | "flat";

interface Face {
  bg: string;
  skin: string;
  hair: string;
  cloth: string;
  accent: string;
  style: HairStyle;
  mouth: Mouth;
  glasses?: boolean;
  blush?: boolean;
}

/** Cartoon faces — offered to member / agent / squad avatars. */
export const AVATAR_FACE_IDS = [
  "rimo",
  "mika",
  "ada",
  "kai",
  "nord",
  "zuri",
  "lo",
  "pim",
  "momo",
  "bald",
  "fring",
  "toco",
] as const;

/** Abstract marks — offered to workspace avatars. */
export const AVATAR_MARK_IDS = [
  "orbit",
  "bloom",
  "prism",
  "wave",
  "grid",
  "blossom",
  "arc",
  "spark",
  "petal",
  "lattice",
  "ripple",
  "facet",
] as const;

export const DEFAULT_AVATAR_IDS = [...AVATAR_FACE_IDS, ...AVATAR_MARK_IDS];

export type DefaultAvatarId = (typeof DEFAULT_AVATAR_IDS)[number];

const isDefaultAvatarId = (id: string): id is DefaultAvatarId =>
  (DEFAULT_AVATAR_IDS as readonly string[]).includes(id);

/** Hair rendered behind the head (long styles, afros). Symmetric about x=32. */
function hairBack(c: Face): string {
  switch (c.style) {
    case "afro":
      return `<circle cx="32" cy="22" r="17" fill="${c.hair}"/>`;
    case "long":
      return `<path d="M15 30c0-11 7-18 17-18s17 7 17 18v16c0 2-4 2-4 0V30c-1-6-6-9-13-9s-12 3-13 9v16c0 2-4 2-4 0Z" fill="${c.hair}"/>`;
    case "bob":
      return `<path d="M16 31c0-11 7-18 16-18s16 7 16 18v9c0 2-3 3-4 1v-9c-1-6-5-9-12-9s-11 3-12 9v9c-1 2-4 1-4-1Z" fill="${c.hair}"/>`;
    default:
      return "";
  }
}

/** Hair / headwear drawn over the head. Symmetric about x=32. */
function hairFront(c: Face): string {
  const cap = `<path d="M17 26c0-9 6-15 15-15s15 6 15 15c-2-6-7-9-15-9s-13 3-15 9Z" fill="${c.hair}"/>`;
  switch (c.style) {
    case "short":
    case "long":
    case "bob":
      return cap;
    case "bun":
      return `${cap}<circle cx="32" cy="10" r="5" fill="${c.hair}"/>`;
    case "buns":
      return `${cap}<circle cx="21" cy="13" r="4.5" fill="${c.hair}"/><circle cx="43" cy="13" r="4.5" fill="${c.hair}"/>`;
    case "curls":
      return `<g fill="${c.hair}"><circle cx="20" cy="23" r="6"/><circle cx="27" cy="16" r="7"/><circle cx="37" cy="16" r="7"/><circle cx="44" cy="23" r="6"/></g>`;
    case "spiky":
      return `${cap}<g fill="${c.hair}"><path d="M21 15l3-8 3 8Z"/><path d="M29 12l3-8 3 8Z"/><path d="M37 15l3-8 3 8Z"/></g>`;
    case "fring":
      return `<path d="M17 26c0-9 6-15 15-15s15 6 15 15c-2-5-6-8-15-8s-13 3-15 8Z" fill="${c.hair}"/><rect x="19" y="20" width="26" height="6" rx="3" fill="${c.hair}"/>`;
    case "cap":
      return `<path d="M18 25c0-8 6-13 14-13s14 5 14 13Z" fill="${c.cloth}"/><ellipse cx="32" cy="25" rx="19" ry="3.5" fill="${c.accent}"/><circle cx="32" cy="12" r="2.5" fill="${c.accent}"/>`;
    case "beanie":
      return `<path d="M17 26c0-10 6-16 15-16s15 6 15 16Z" fill="${c.cloth}"/><rect x="15" y="23" width="34" height="5.5" rx="2.75" fill="${c.accent}"/><circle cx="32" cy="8" r="3.5" fill="${c.accent}"/>`;
    case "afro":
    case "bald":
      return "";
  }
}

/** Darkens a #rrggbb hex by a fixed ratio for neck/shadow tones. */
function shade(hex: string): string {
  const n = parseInt(hex.slice(1), 16);
  const f = 0.86;
  const r = Math.round(((n >> 16) & 255) * f);
  const g = Math.round(((n >> 8) & 255) * f);
  const b = Math.round((n & 255) * f);
  return `#${((r << 16) | (g << 8) | b).toString(16).padStart(6, "0")}`;
}

function face(c: Face): string {
  const skinShade = shade(c.skin);
  const eye = `<g fill="#3f3f46"><circle cx="26.5" cy="31" r="2.1"/><circle cx="37.5" cy="31" r="2.1"/></g>`;
  const mouth =
    c.mouth === "grin"
      ? `<path d="M26 37h12a6 6 0 0 1-12 0Z" fill="#7c2d12"/>`
      : c.mouth === "flat"
        ? `<path d="M27 38h10" stroke="#8a4b2a" stroke-width="2" stroke-linecap="round"/>`
        : `<path d="M26 37c2 3.5 10 3.5 12 0" fill="none" stroke="#8a4b2a" stroke-width="2" stroke-linecap="round"/>`;
  const blush = c.blush
    ? `<g fill="#f9a8d4" opacity="0.6"><circle cx="23" cy="36" r="3"/><circle cx="41" cy="36" r="3"/></g>`
    : "";
  const glasses = c.glasses
    ? `<g fill="none" stroke="#334155" stroke-width="1.8"><circle cx="26.5" cy="31" r="5"/><circle cx="37.5" cy="31" r="5"/><path d="M31.5 31h1"/></g>`
    : "";

  return [
    `<rect width="64" height="64" fill="${c.bg}"/>`,
    `<path d="M12 64c0-11 9-16 20-16s20 5 20 16Z" fill="${c.cloth}"/>`,
    `<rect x="28" y="41" width="8" height="9" rx="3.5" fill="${skinShade}"/>`,
    hairBack(c),
    `<circle cx="17.5" cy="32" r="3" fill="${c.skin}"/><circle cx="46.5" cy="32" r="3" fill="${c.skin}"/>`,
    `<circle cx="32" cy="31" r="15" fill="${c.skin}"/>`,
    hairFront(c),
    blush,
    eye,
    mouth,
    glasses,
  ].join("");
}

/** Abstract, centred logo marks on a tinted plate — for workspaces. */
const MARKS: Record<(typeof AVATAR_MARK_IDS)[number], string> = {
  orbit: `<rect width="64" height="64" fill="#3b82f6"/><circle cx="32" cy="32" r="18" fill="none" stroke="#dbeafe" stroke-width="4"/><circle cx="50" cy="32" r="6" fill="#fbbf24"/><circle cx="14" cy="32" r="4" fill="#dbeafe"/>`,
  bloom: `<rect width="64" height="64" fill="#8b5cf6"/><g fill="#ede9fe"><circle cx="32" cy="18" r="8"/><circle cx="32" cy="46" r="8"/><circle cx="18" cy="32" r="8"/><circle cx="46" cy="32" r="8"/></g><circle cx="32" cy="32" r="8" fill="#f59e0b"/>`,
  prism: `<rect width="64" height="64" fill="#0ea5e9"/><path d="M32 12 54 50 10 50Z" fill="#e0f2fe"/><path d="M32 12 32 50 10 50Z" fill="#7dd3fc"/>`,
  wave: `<rect width="64" height="64" fill="#14b8a6"/><path d="M0 40c8-10 16-10 24 0s16 10 24 0 12-8 16-4v28H0Z" fill="#ccfbf1"/><path d="M0 30c8-10 16-10 24 0s16 10 24 0 12-8 16-4" fill="none" stroke="#0f766e" stroke-width="3"/>`,
  grid: `<rect width="64" height="64" fill="#f43f5e"/><g fill="#ffe4e6"><rect x="14" y="14" width="14" height="14" rx="3"/><rect x="36" y="14" width="14" height="14" rx="3"/><rect x="14" y="36" width="14" height="14" rx="3"/></g><rect x="36" y="36" width="14" height="14" rx="3" fill="#fbbf24"/>`,
  blossom: `<rect width="64" height="64" fill="#ec4899"/><g fill="#fce7f3"><circle cx="32" cy="19" r="7"/><circle cx="44" cy="28" r="7"/><circle cx="39" cy="43" r="7"/><circle cx="25" cy="43" r="7"/><circle cx="20" cy="28" r="7"/></g><circle cx="32" cy="32" r="6" fill="#fde047"/>`,
  arc: `<rect width="64" height="64" fill="#6366f1"/><path d="M12 48a20 20 0 0 1 40 0" fill="none" stroke="#e0e7ff" stroke-width="6" stroke-linecap="round"/><circle cx="32" cy="22" r="5" fill="#fbbf24"/>`,
  spark: `<rect width="64" height="64" fill="#f59e0b"/><path d="M32 10c2 12 10 20 22 22-12 2-20 10-22 22-2-12-10-20-22-22 12-2 20-10 22-22Z" fill="#fffbeb"/>`,
  petal: `<rect width="64" height="64" fill="#22c55e"/><g fill="#dcfce7"><path d="M32 32c0-14 14-14 14 0s-14 14-14 0Z"/><path d="M32 32c0 14-14 14-14 0s14-14 14 0Z"/></g><circle cx="32" cy="32" r="5" fill="#fde047"/>`,
  lattice: `<rect width="64" height="64" fill="#06b6d4"/><g stroke="#ecfeff" stroke-width="4" stroke-linecap="round"><path d="M16 48 48 16"/><path d="M16 32 32 16"/><path d="M32 48 48 32"/></g>`,
  ripple: `<rect width="64" height="64" fill="#a855f7"/><g fill="none" stroke="#f3e8ff" stroke-width="4"><circle cx="32" cy="32" r="7"/><circle cx="32" cy="32" r="16"/><circle cx="32" cy="32" r="25"/></g>`,
  facet: `<rect width="64" height="64" fill="#ef4444"/><path d="M32 12 52 32 32 52 12 32Z" fill="#fee2e2"/><path d="M32 12 52 32 32 32Z" fill="#fca5a5"/>`,
};

const FACES: Record<(typeof AVATAR_FACE_IDS)[number], Face> = {
  rimo: { bg: "#bfdbfe", skin: "#ffd9b3", hair: "#4b3621", cloth: "#4f46e5", accent: "#c7d2fe", style: "short", mouth: "smile" },
  mika: { bg: "#fbcfe8", skin: "#f2c9a0", hair: "#2d2d2d", cloth: "#db2777", accent: "#fde68a", style: "bun", mouth: "grin", blush: true },
  ada: { bg: "#bbf7d0", skin: "#e8b98c", hair: "#6b4423", cloth: "#059669", accent: "#d1fae5", style: "curls", mouth: "smile", glasses: true },
  kai: { bg: "#fed7aa", skin: "#ffdbac", hair: "#8b5e34", cloth: "#ea580c", accent: "#fff7ed", style: "cap", mouth: "flat" },
  nord: { bg: "#ddd6fe", skin: "#f2c9a0", hair: "#3f3f46", cloth: "#7c3aed", accent: "#f5f3ff", style: "beanie", mouth: "smile" },
  zuri: { bg: "#a5f3fc", skin: "#8d5524", hair: "#1c1917", cloth: "#0891b2", accent: "#ecfeff", style: "spiky", mouth: "grin" },
  lo: { bg: "#fef08a", skin: "#c68642", hair: "#292524", cloth: "#ca8a04", accent: "#fefce8", style: "afro", mouth: "smile" },
  pim: { bg: "#fecaca", skin: "#ffd9b3", hair: "#b8543b", cloth: "#dc2626", accent: "#fee2e2", style: "long", mouth: "smile", blush: true },
  momo: { bg: "#c7d2fe", skin: "#e8b98c", hair: "#4b3621", cloth: "#4338ca", accent: "#e0e7ff", style: "bob", mouth: "flat", glasses: true },
  bald: { bg: "#99f6e4", skin: "#f2c9a0", hair: "#292524", cloth: "#0d9488", accent: "#ccfbf1", style: "bald", mouth: "smile" },
  fring: { bg: "#e9d5ff", skin: "#ffdbac", hair: "#6b4423", cloth: "#9333ea", accent: "#f3e8ff", style: "fring", mouth: "smile" },
  toco: { bg: "#bae6fd", skin: "#c68642", hair: "#1c1917", cloth: "#0284c7", accent: "#e0f2fe", style: "buns", mouth: "grin", blush: true },
};

const AVATAR_SVGS: Record<DefaultAvatarId, string> = {
  ...Object.fromEntries(AVATAR_FACE_IDS.map((id) => [id, face(FACES[id])])),
  ...MARKS,
} as Record<DefaultAvatarId, string>;

/** Returns the SVG markup for a default avatar id, or null when unknown. */
export function getDefaultAvatarSvg(id: string): string | null {
  if (!isDefaultAvatarId(id)) return null;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64">${AVATAR_SVGS[id]}</svg>`;
}

/** Encodes a default avatar as a data URI usable as an `<img>` src. */
export function getDefaultAvatarDataUri(id: string): string | null {
  const svg = getDefaultAvatarSvg(id);
  if (!svg) return null;
  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

/**
 * Extracts the default avatar id from a stored `avatar_url` value, or null when
 * the value is not a default avatar.
 */
export function parseAvatarDefault(value?: string | null): string | null {
  if (!value?.startsWith(AVATAR_DEFAULT_PREFIX)) return null;

  const id = value.slice(AVATAR_DEFAULT_PREFIX.length).trim();
  return id || null;
}

/**
 * Builds the value to persist in `avatar_url` for a default avatar. The prefix
 * stays private to this module so the marker format has one owner on the
 * client, matching the emoji prefix convention.
 */
export function formatAvatarDefault(id: DefaultAvatarId): string {
  return AVATAR_DEFAULT_PREFIX + id;
}
