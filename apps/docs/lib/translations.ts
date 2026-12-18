import type { Translations } from "fumadocs-ui/i18n";
import type { Lang } from "./i18n";

// Fumadocs built-in UI strings (search, TOC, last-updated, etc.) per locale.
// English uses Fumadocs defaults, so only the translated locales override them.
export const uiTranslations: Partial<Record<Lang, Partial<Translations>>> = {
  zh: {
    "Search(search trigger)": "搜索",
    "Search(search dialog)": "搜索",
    "No results found(search dialog)": "没有找到结果",
    "On this page(table of contents)": "本页目录",
    "No Headings(table of contents)": "无章节",
    "Last updated on(page footer)": "最后更新于",
    "Choose a language(language switcher)": "选择语言",
    "Choose a language(language switcher)(aria-label)": "选择语言",
    "Next Page(pagination)": "下一页",
    "Previous Page(pagination)": "上一页",
    "Toggle Theme(theme switcher)(aria-label)": "切换主题",
    "Edit on GitHub(edit page)": "在 GitHub 上编辑",
  },
};

// Display name shown in the LanguageToggle dropdown.
export const localeLabels: Record<Lang, string> = {
  en: "English",
  zh: "简体中文",
};

// Copy for the welcome page (Hero + Byline). Pages are translated as MDX;
// this dict only carries TSX-rendered chrome above the MDX body.
export const homeCopy = {
  en: {
    eyebrow: "Multica Docs",
    titleLead: "Humans and agents,",
    titleAccent: "in one place.",
    byline: ["Getting started", "Updated July 2026", "2 min read"],
  },
  zh: {
    eyebrow: "Multica 文档",
    titleLead: "Multica 是人类与 AI 智能体",
    titleAccent: "共同工作的地方。",
    byline: ["开始使用", "2026 年 7 月更新", "阅读约 2 分钟"],
  },
} as const satisfies Record<Lang, unknown>;

// Chrome around the editorial demos embedded in docs pages. Each demo keeps
// its own scenario copy next to its component.
export const demoChromeCopy = {
  en: { play: "Play", pause: "Pause", replay: "Replay", reset: "Reset" },
  zh: { play: "播放", pause: "暂停", replay: "重播", reset: "重置" },
} as const satisfies Record<Lang, unknown>;
