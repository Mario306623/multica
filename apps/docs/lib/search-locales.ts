import type { createFromSource } from "fumadocs-core/search/server";

type LocaleMap = NonNullable<
  NonNullable<Parameters<typeof createFromSource>[1]>["localeMap"]
>;

// Orama doesn't ship a Chinese tokenizer and its built-in English regex
// strips Han characters entirely, so a Chinese locale left on the default
// would either return empty results or throw. Tokenize CJK input
// character-by-character and keep Latin/digit runs whole — gives serviceable
// recall for Chinese docs while letting Romanized terms (product names, CLI
// commands) still match.
export function tokenizeCJK(raw: string): string[] {
  const tokens: string[] = [];
  const regex = /[一-鿿㐀-䶿]|[A-Za-z0-9]+/g;
  const lower = raw.toLowerCase();
  let match: RegExpExecArray | null;
  while ((match = regex.exec(lower)) !== null) {
    tokens.push(match[0]);
  }
  return tokens;
}

// Orama settings per translated locale, keyed by the codes in lib/i18n.ts.
// Every locale that is not plain Latin text needs an entry here, or search
// silently falls back to the English tokenizer.
export const searchLocaleMap = {
  zh: {
    components: {
      tokenizer: {
        language: "english",
        normalizationCache: new Map(),
        tokenize: tokenizeCJK,
      },
    },
  },
} satisfies LocaleMap;
