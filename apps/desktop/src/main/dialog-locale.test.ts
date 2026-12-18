import { afterEach, describe, expect, it } from "vitest";
import {
  getEffectiveDialogLocale,
  resolveDialogLocale,
  setAppDialogLocale,
} from "./dialog-locale";

describe("resolveDialogLocale", () => {
  afterEach(() => {
    setAppDialogLocale(null);
  });

  it("prefers the renderer's in-app locale override over the OS system locale", () => {
    expect(getEffectiveDialogLocale(() => "zh-CN")).toBe("zh-CN");
    setAppDialogLocale("en");
    expect(getEffectiveDialogLocale(() => "zh-CN")).toBe("en");
    expect(resolveDialogLocale(getEffectiveDialogLocale(() => "zh-CN"))).toBe("en");
    setAppDialogLocale(null);
    expect(getEffectiveDialogLocale(() => "zh-CN")).toBe("zh-CN");
  });
  it("reads every Chinese tag as the Simplified copy", () => {
    expect(resolveDialogLocale("zh-CN")).toBe("zh-Hans");
    expect(resolveDialogLocale("zh_CN")).toBe("zh-Hans");
    expect(resolveDialogLocale("zh-Hans-SG")).toBe("zh-Hans");
    expect(resolveDialogLocale("zh-TW")).toBe("zh-Hans");
    expect(resolveDialogLocale("zh-Hant-HK")).toBe("zh-Hans");
  });

  it("falls back to English for unknown or empty locales", () => {
    expect(resolveDialogLocale("")).toBe("en");
    expect(resolveDialogLocale("de-DE")).toBe("en");
    expect(resolveDialogLocale("ko-KR")).toBe("en");
    expect(resolveDialogLocale("kok-IN")).toBe("en");
  });
});
