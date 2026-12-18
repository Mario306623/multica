import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { SUPPORTED_LOCALES } from "@multica/core/i18n";
import settings from "../locales/zh-Hans/settings.json";
import { useLanguageSwitch } from "./use-language-switch";

const state = vi.hoisted(() => ({
  language: "zh-Hans",
  persist: vi.fn(),
  updateMe: vi.fn(),
}));

vi.mock("../i18n", () => ({
  useT: () => ({
    t: (selector: (resource: typeof settings) => string) => selector(settings),
    i18n: { language: state.language },
  }),
}));

vi.mock("@multica/core/i18n/react", () => ({
  useLocaleAdapter: () => ({ persist: state.persist }),
}));

vi.mock("@multica/core/auth", () => ({
  useAuthStore: (selector: (store: { user: null }) => unknown) =>
    selector({ user: null }),
}));

vi.mock("@multica/core/api", () => ({
  api: { updateMe: state.updateMe },
}));

beforeEach(() => {
  state.language = "zh-Hans";
  vi.clearAllMocks();
});

describe("shared language switch", () => {
  it("offers every supported locale in Settings and the account menu", () => {
    const { result } = renderHook(() => useLanguageSwitch());

    expect(result.current.options.map(({ value }) => value)).toEqual(
      [...SUPPORTED_LOCALES],
    );
    expect(result.current.options.find(({ value }) => value === "en")).toEqual({
      value: "en",
      label: "English",
    });
    expect(result.current.options.find(({ value }) => value === "zh-Hans")).toEqual({
      value: "zh-Hans",
      label: "简体中文",
    });
  });

  it.each(["zh-Hans", "zh-CN"])(
    "recognizes %s and avoids persisting an unchanged Chinese language",
    async (language) => {
      state.language = language;
      const { result } = renderHook(() => useLanguageSwitch());

      expect(result.current.currentLocale).toBe("zh-Hans");
      await result.current.changeLanguage("zh-Hans");
      expect(state.persist).not.toHaveBeenCalled();
      expect(state.updateMe).not.toHaveBeenCalled();
    },
  );

  it.each(["en", "en-US"])(
    "recognizes %s and avoids persisting an unchanged English language",
    async (language) => {
      state.language = language;
      const { result } = renderHook(() => useLanguageSwitch());

      expect(result.current.currentLocale).toBe("en");
      await result.current.changeLanguage("en");
      expect(state.persist).not.toHaveBeenCalled();
      expect(state.updateMe).not.toHaveBeenCalled();
    },
  );
});
