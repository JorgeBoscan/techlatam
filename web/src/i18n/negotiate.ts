import { COUNTRY_LOCALE } from "./country-locale";
import { DEFAULT_LOCALE, isSupportedLocale, type Locale } from "./locales";

/**
 * Everything the negotiation chain needs, already resolved to plain
 * values. Deliberately an injected environment rather than reads baked
 * into the function: two of these four sources (`accountLocale`,
 * `viewerCountry`) don't exist locally at all (one needs a signed-in
 * session that lands in WP12, the other needs the CloudFront Function
 * that lands with the AWS lane), so without injection only the happy
 * path would ever be testable. See negotiate.test.ts.
 */
export interface LocaleEnvironment {
  /** `users.locale`, once a session exists (WP12). Undefined when signed out. */
  accountLocale?: Locale;
  /** `localStorage.tl.locale`, read in try/catch by readStoredLocale(). */
  storedLocale?: Locale;
  /** `navigator.languages`, read by readBrowserLanguages(). May be empty. */
  browserLanguages?: readonly string[];
  /** ISO 3166-1 alpha-2, from the edge header/geo.json. Absence is normal, not an error. */
  viewerCountry?: string;
}

/**
 * ARCHITECTURE §12's five-step chain, first match wins: account locale,
 * stored choice, browser languages, viewer country, `en`. A pure
 * function of its environment — no I/O, so it needs no browser to test.
 */
export function negotiateLocale(env: Readonly<LocaleEnvironment>): Locale {
  if (env.accountLocale !== undefined) {
    return env.accountLocale;
  }
  if (env.storedLocale !== undefined) {
    return env.storedLocale;
  }
  const browserMatch = matchBrowserLanguage(env.browserLanguages);
  if (browserMatch !== undefined) {
    return browserMatch;
  }
  const countryMatch = matchCountry(env.viewerCountry);
  if (countryMatch !== undefined) {
    return countryMatch;
  }
  return DEFAULT_LOCALE;
}

/**
 * Matches on the primary subtag only: `navigator.languages` entries
 * carry regions (`es-CL`, `pt-PT`). `pt-PT` resolves to `pt` even though
 * the product's Portuguese content is Brazilian — the product's choice
 * (there is no separate European-Portuguese content to pick instead),
 * not a bug.
 */
function matchBrowserLanguage(languages: readonly string[] | undefined): Locale | undefined {
  for (const language of languages ?? []) {
    const primary = language.split("-")[0]?.toLowerCase();
    if (primary !== undefined && isSupportedLocale(primary)) {
      return primary;
    }
  }
  return undefined;
}

function matchCountry(country: string | undefined): Locale | undefined {
  if (country === undefined) {
    return undefined;
  }
  return COUNTRY_LOCALE[country.toUpperCase()];
}
