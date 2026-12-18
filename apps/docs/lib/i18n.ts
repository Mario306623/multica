import { defineI18n } from "fumadocs-core/i18n";

// English is the default; Simplified Chinese (/zh/) is the only translation.
// hideLocale: 'default-locale' keeps English URLs prefix-free (`/docs/`) while
// translated locales live under `/docs/<lang>/...`.
// parser: 'dot' picks up `page.<lang>.mdx` (e.g. `page.zh.mdx`) and
// `meta.<lang>.json`.
export const i18n = defineI18n({
  languages: ["en", "zh"],
  defaultLanguage: "en",
  hideLocale: "default-locale",
  parser: "dot",
});

export type Lang = (typeof i18n.languages)[number];

export function asLang(lang: string): Lang {
  return (i18n.languages as readonly string[]).includes(lang)
    ? (lang as Lang)
    : (i18n.defaultLanguage as Lang);
}
