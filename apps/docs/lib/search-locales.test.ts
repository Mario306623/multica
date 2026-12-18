// @vitest-environment node
import { describe, expect, it } from "vitest";
import { i18n } from "./i18n";
import { searchLocaleMap, tokenizeCJK } from "./search-locales";

describe("searchLocaleMap", () => {
  it("covers every Chinese locale declared in i18n with the character-level tokenizer", () => {
    // The Latin-script locale (en) can use Orama's default tokenizer; every
    // Chinese locale needs the CJK one or search returns nothing for Han text.
    const chinese = i18n.languages.filter((lang) => lang.startsWith("zh"));
    expect(chinese).toEqual(["zh"]);
    expect(searchLocaleMap.zh.components.tokenizer.tokenize).toBe(tokenizeCJK);
  });
});

describe("tokenizers", () => {
  it("splits Han characters and keeps Romanized terms whole", () => {
    expect(tokenizeCJK("用 Claude Code 執行")).toEqual(["用", "claude", "code", "執", "行"]);
  });
});
