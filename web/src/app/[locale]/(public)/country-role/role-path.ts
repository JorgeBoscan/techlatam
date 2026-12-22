import { type Locale, localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, type CountryStats } from "@/lib/country-stats";
import type { RoleFamily } from "@/lib/country-stats/types";

/** The country page's address in this locale: the locale's segment, then the country's slug. */
export function countryPath(locale: Locale, country: CountryStats): string {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return `${localePath(locale)}/${COUNTRY_PATH_SEGMENT[locale]}/${country.slugs[locale]}`;
}

/** The country by job type page's address in this locale: the country page's, then the job type's slug. */
export function rolePath(locale: Locale, country: CountryStats, family: RoleFamily): string {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return `${countryPath(locale, country)}/${family.slugs[locale]}`;
}
