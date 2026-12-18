import type { LandingPathLocale } from "./landing-locale-path";

export function docsHrefForLocale(locale: LandingPathLocale): string {
  if (locale === "zh-Hans") return "/docs/zh";
  return "/docs";
}
