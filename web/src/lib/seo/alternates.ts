// T054: hreflang alternates + x-default. ARCHITECTURE §12.1 specifies
// `en`, `es` and `pt-BR` as the hreflang codes — deliberately NOT
// `src/i18n/locales.ts`'s `INTL_TAG` (`en-US`/`es`/`pt-BR`), which feeds
// `lang` and `Intl` formatters, a different consumer with a different
// value for `en` and (per that file's own comment) a deliberately
// different one for `es` too. Collapsing the two would make one of
// them wrong.
import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

import { absoluteUrl } from "./site";

const HREFLANG: Record<Locale, string> = { en: "en", es: "es", pt: "pt-BR" };

export interface PageAlternates {
  canonical: string;
  languages: Record<string, string>;
}

/**
 * Builds canonical + hreflang alternates (+ `x-default` -> the `/en/`
 * equivalent, ARCHITECTURE §12.1) from the *same logical page's* path
 * in every locale. `pathsByLocale` must already be the equivalent page
 * per locale — for most pages that's `samePathPerLocale`'s identical
 * suffix; for a country page it's WP09's cross-locale slug mapping
 * (`country-stats`'s `mapCountrySlugForLocale`), never a prefix
 * substitution (a wrong alternate is worse than none — T054's purpose).
 */
export function buildAlternates(locale: Locale, pathsByLocale: Record<Locale, string>): PageAlternates {
  const languages: Record<string, string> = { "x-default": absoluteUrl(pathsByLocale.en) };
  for (const loc of SUPPORTED_LOCALES) {
    // eslint-disable-next-line security/detect-object-injection -- loc: Locale is a closed three-member union, never external input.
    languages[HREFLANG[loc]] = absoluteUrl(pathsByLocale[loc]);
  }
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return { canonical: absoluteUrl(pathsByLocale[locale]), languages };
}

/** The common case: one path suffix, identical across all three locale prefixes (every public page except the per-locale country routes, see `COUNTRY_PATH_SEGMENT`). `suffix` starts with "/", or is "" for a locale's root. */
export function samePathPerLocale(suffix: string): Record<Locale, string> {
  const result: Partial<Record<Locale, string>> = {};
  for (const loc of SUPPORTED_LOCALES) {
    // eslint-disable-next-line security/detect-object-injection -- loc: Locale is a closed three-member union, never external input.
    result[loc] = `/${loc}${suffix}`;
  }
  return result as Record<Locale, string>;
}
