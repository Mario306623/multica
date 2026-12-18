import { cache } from "react";
import { cookies, headers } from "next/headers";
import { LOCALE_COOKIE } from "@multica/core/i18n";
import { MULTICA_LOCALE_HEADER, resolveLocaleFromSignals } from "./locale-routing";
import { landingPathLocale, type LandingPathLocale } from "./landing-locale-path";

/**
 * The marketing site's language for the current request. The proxy fixes it for
 * a prefixed URL (`/zh/download`); without that header the visitor's own
 * signals decide, mapped onto the languages the site is translated into.
 */
export const getLandingRequestLocale = cache(
  async (): Promise<LandingPathLocale> => {
    const headerList = await headers();
    const headerLocale = headerList.get(MULTICA_LOCALE_HEADER);
    if (headerLocale) return landingPathLocale(headerLocale);

    const cookieStore = await cookies();
    return landingPathLocale(
      resolveLocaleFromSignals({
        cookieLocale: cookieStore.get(LOCALE_COOKIE)?.value,
        acceptLanguage: headerList.get("accept-language"),
      }),
    );
  },
);
