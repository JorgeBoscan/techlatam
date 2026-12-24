import type { Locale } from "@/i18n/locales";

import type { CountryStats } from "./types";

/** Country chips the country page shows (Country.dc.html shows seven). */
export const CHIP_COUNT = 7;

/**
 * Ordering (T046): eligible jobs descending — more useful to a visitor
 * scanning for where the most roles are — with ties broken by the
 * localized name through `Intl.Collator` (a plain string sort mis-sorts
 * accented Spanish/Portuguese names, T046's edge case) so the order is
 * fully deterministic and never depends on the fixture's own array
 * order (an unstable sort would make every build diff, per T046's
 * validation item).
 */
export function sortCountriesForIndex(locale: Locale, countries: readonly CountryStats[]): CountryStats[] {
  const collator = new Intl.Collator(locale === "pt" ? "pt-BR" : locale);
  return [...countries].sort((a, b) => {
    if (a.eligible_jobs !== b.eligible_jobs) {
      return b.eligible_jobs - a.eligible_jobs;
    }
    // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
    return collator.compare(a.names[locale], b.names[locale]);
  });
}

/** Highest count first; equal counts by name in the page's language (the Coverage page's countries card). */
export function byCount(locale: Locale): (a: CountryStats, b: CountryStats) => number {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return (a, b) => b.eligible_jobs - a.eligible_jobs || a.names[locale].localeCompare(b.names[locale], locale);
}
