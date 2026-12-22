/**
 * Built-in "default" avatars: a small curated family of cartoon faces users
 * can pick instead of uploading an image or choosing an emoji. They share the
 * `avatar_url` column with emoji avatars through a private `default:<id>`
 * marker (mirror of the `emoji:` prefix in ./avatar-emoji.ts), so the whole
 * upload/persist/render chain is unchanged for callers.
 *
 * Each avatar is generated from a {@link Face} recipe into a self-contained SVG
 * string on a 64x64 grid. Rendering turns it into a `data:image/svg+xml` URI so
 * it flows through the same `<img>` path as an uploaded image, keeping the
 * theme's `--avatar-radius` shape applied. Faces are centred with a soft
 * background ring so a circular crop reads as a portrait.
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
  | "pony"
  | "bob"
  | "bald"
  | "side"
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

/** The ids offered by the picker, in display order. */
export const DEFAULT_AVATAR_IDS = [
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
  "sue",
  "toco",
] as const;

export type DefaultAvatarId = (typeof DEFAULT_AVATAR_IDS)[number];

const isDefaultAvatarId = (id: string): id is DefaultAvatarId =>
  (DEFAULT_AVATAR_IDS as readonly string[]).includes(id);

/** Hair rendered behind the head (long styles, afros) vs. on top of it. */
function hairBack(c: Face): string {
  switch (c.style) {
    case "afro":
      return `<circle cx="32" cy="22" r="17" fill="${c.hair}"/>`;
    case "pony":
      return `<path d="M46 24c8 1 10 13 6 22l-6-2c3-8 2-15-3-17Z" fill="${c.hair}"/>`;
    case "bob":
      return `<path d="M15 32c0-11 7-18 17-18s17 7 17 18v13c0 2-3 3-4 1v-13c-1-6-6-9-13-9s-12 3-13 9v13c-1 2-4 1-4-1Z" fill="${c.hair}"/>`;
    default:
      return "";
  }
}

function hairFront(c: Face): string {
  const cap = `<path d="M17 26c0-9 6-15 15-15s15 6 15 15c-2-6-7-9-15-9s-13 3-15 9Z" fill="${c.hair}"/>`;
  switch (c.style) {
    case "short":
    case "pony":
    case "bob":
      return cap;
    case "bun":
      return `${cap}<circle cx="32" cy="10" r="5" fill="${c.hair}"/>`;
    case "buns":
      return `${cap}<circle cx="21" cy="13" r="4.5" fill="${c.hair}"/><circle cx="43" cy="13" r="4.5" fill="${c.hair}"/>`;
    case "curls":
      return `<g fill="${c.hair}"><circle cx="20" cy="23" r="6"/><circle cx="28" cy="16" r="7"/><circle cx="38" cy="16" r="7"/><circle cx="45" cy="23" r="6"/></g>`;
    case "spiky":
      return `${cap}<g fill="${c.hair}"><path d="M20 15l2-7 3 7Z"/><path d="M30 12l3-7 3 7Z"/><path d="M41 15l3-7 2 7Z"/></g>`;
    case "side":
      return `<path d="M17 26c0-9 6-15 15-15s15 6 15 15c-3-6-9-9-18-8-5 1-9 4-12 8Z" fill="${c.hair}"/><path d="M47 12c4 3 5 8 4 13-3-4-6-6-10-7Z" fill="${c.hair}"/>`;
    case "cap":
      return `<path d="M17 25c0-9 6-14 15-14s15 5 15 14Z" fill="${c.cloth}"/><path d="M47 22h13a2.5 2.5 0 0 1 0 5H47Z" fill="${c.accent}"/><circle cx="32" cy="12" r="2.5" fill="${c.accent}"/>`;
    case "beanie":
      return `<path d="M17 26c0-10 6-16 15-16s15 6 15 16Z" fill="${c.cloth}"/><rect x="15" y="23" width="34" height="5.5" rx="2.75" fill="${c.accent}"/><circle cx="32" cy="8" r="3.5" fill="${c.accent}"/>`;
    case "afro":
    case "bald":
      return "";
  }
}

function face(c: Face): string {
  const skinShade = shade(c.skin);
  const eye = `<g fill="#3f3f46"><circle cx="26.5" cy="30" r="2.1"/><circle cx="37.5" cy="30" r="2.1"/></g>`;
  const mouth =
    c.mouth === "grin"
      ? `<path d="M26 36h12a6 6 0 0 1-12 0Z" fill="#7c2d12"/>`
      : c.mouth === "flat"
        ? `<path d="M27 37h10" stroke="#8a4b2a" stroke-width="2" stroke-linecap="round"/>`
        : `<path d="M26 36c2 3.5 10 3.5 12 0" fill="none" stroke="#8a4b2a" stroke-width="2" stroke-linecap="round"/>`;
  const blush = c.blush
    ? `<g fill="#f9a8d4" opacity="0.6"><circle cx="23" cy="35" r="3"/><circle cx="41" cy="35" r="3"/></g>`
    : "";
  const glasses = c.glasses
    ? `<g fill="none" stroke="#334155" stroke-width="1.8"><circle cx="26.5" cy="30" r="5"/><circle cx="37.5" cy="30" r="5"/><path d="M31.5 30h1"/></g>`
    : "";

  return [
    `<rect width="64" height="64" fill="${c.bg}"/>`,
    `<path d="M12 64c0-11 9-16 20-16s20 5 20 16Z" fill="${c.cloth}"/>`,
    `<rect x="28" y="40" width="8" height="9" rx="3.5" fill="${skinShade}"/>`,
    hairBack(c),
    `<circle cx="17.5" cy="31" r="3" fill="${c.skin}"/><circle cx="46.5" cy="31" r="3" fill="${c.skin}"/>`,
    `<circle cx="32" cy="30" r="15" fill="${c.skin}"/>`,
    hairFront(c),
    blush,
    eye,
    mouth,
    glasses,
  ].join("");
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

const FACES: Record<DefaultAvatarId, Face> = {
  rimo: { bg: "#bfdbfe", skin: "#ffd9b3", hair: "#4b3621", cloth: "#4f46e5", accent: "#c7d2fe", style: "short", mouth: "smile" },
  mika: { bg: "#fbcfe8", skin: "#f2c9a0", hair: "#2d2d2d", cloth: "#db2777", accent: "#fde68a", style: "bun", mouth: "grin", blush: true },
  ada: { bg: "#bbf7d0", skin: "#e8b98c", hair: "#6b4423", cloth: "#059669", accent: "#d1fae5", style: "curls", mouth: "smile", glasses: true },
  kai: { bg: "#fed7aa", skin: "#ffdbac", hair: "#8b5e34", cloth: "#ea580c", accent: "#fff7ed", style: "cap", mouth: "flat" },
  nord: { bg: "#ddd6fe", skin: "#f2c9a0", hair: "#3f3f46", cloth: "#7c3aed", accent: "#f5f3ff", style: "beanie", mouth: "smile" },
  zuri: { bg: "#a5f3fc", skin: "#8d5524", hair: "#1c1917", cloth: "#0891b2", accent: "#ecfeff", style: "spiky", mouth: "grin" },
  lo: { bg: "#fef08a", skin: "#c68642", hair: "#292524", cloth: "#ca8a04", accent: "#fefce8", style: "afro", mouth: "smile" },
  pim: { bg: "#fecaca", skin: "#ffd9b3", hair: "#b8543b", cloth: "#dc2626", accent: "#fee2e2", style: "pony", mouth: "smile", blush: true },
  momo: { bg: "#c7d2fe", skin: "#e8b98c", hair: "#4b3621", cloth: "#4338ca", accent: "#e0e7ff", style: "bob", mouth: "flat", glasses: true },
  bald: { bg: "#99f6e4", skin: "#f2c9a0", hair: "#292524", cloth: "#0d9488", accent: "#ccfbf1", style: "bald", mouth: "smile" },
  sue: { bg: "#e9d5ff", skin: "#ffdbac", hair: "#6b4423", cloth: "#9333ea", accent: "#f3e8ff", style: "side", mouth: "smile" },
  toco: { bg: "#bae6fd", skin: "#c68642", hair: "#1c1917", cloth: "#0284c7", accent: "#e0f2fe", style: "buns", mouth: "grin", blush: true },
};

const AVATAR_SVGS: Record<DefaultAvatarId, string> = Object.fromEntries(
  DEFAULT_AVATAR_IDS.map((id) => [id, face(FACES[id])]),
) as Record<DefaultAvatarId, string>;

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
