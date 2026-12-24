// Country routes for client components (the locale menu, the header): the URL segment per locale and the
// cross-locale slug mapping. It reads only `country-slugs.json` (iso2 and slugs, no numbers and no company
// names), so the country statistics never reach a client bundle; `index.ts` holds those and is server-only.
// The tables are generated from the build's countries file (scripts/write-country-slugs.ts) and git-ignored.
import { type Locale, localePath } from "../../i18n/locales";
import countrySlugs from "./country-slugs.json";
import roleSlugs from "./role-slugs.json";

interface CountrySlugs {
  readonly iso2: string;
  /** Whether the country has its introduction in all three languages (a published country; see `isPublished`). */
  readonly intro: boolean;
  readonly slugs: Readonly<Record<Locale, string>>;
}

interface RoleSlugs {
  readonly key: string;
  readonly slugs: Readonly<Record<Locale, string>>;
}

const slugs: readonly CountrySlugs[] = countrySlugs;
const roles: readonly RoleSlugs[] = roleSlugs;

/**
 * The URL segment after the locale prefix for each locale's country route (ARCHITECTURE §12.2's three
 * shapes). Config, not a slug — see country-route.ts for the folders that use it.
 */
export const COUNTRY_PATH_SEGMENT: Record<Locale, string> = {
  en: "tech-jobs",
  es: "empleos-tecnologia",
  pt: "vagas-tecnologia",
};

/**
 * Cross-locale slug mapping (T047): given a country's slug in one locale, returns its slug in another.
 * Used by `src/components/shell/locale-menu.tsx`'s `mapPathForLocale`: slugs differ per locale, so a
 * string-replace of the locale prefix alone would 404 on a country page (decision row 44).
 */
export function mapCountrySlugForLocale(fromLocale: Locale, slug: string, toLocale: Locale): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- Locale is a closed three-member union, never external input.
  const country = slugs.find((c) => c.slugs[fromLocale] === slug);
  // eslint-disable-next-line security/detect-object-injection -- Locale is a closed three-member union, never external input.
  return country?.slugs[toLocale];
}

/** The same mapping for a job type's slug (the third segment of `/{locale}/{segment}/{country}/{type}`). */
export function mapRoleSlugForLocale(fromLocale: Locale, slug: string, toLocale: Locale): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- Locale is a closed three-member union, never external input.
  const role = roles.find((r) => r.slugs[fromLocale] === slug);
  // eslint-disable-next-line security/detect-object-injection -- Locale is a closed three-member union, never external input.
  return role?.slugs[toLocale];
}

/**
 * The address of the country page this build has for `iso2`, or undefined when the build has none: a live answer
 * may list a country this build never made a page for, and such an item is text, never a dead link. The slug comes
 * from the build's own table, never from the answer.
 */
export function builtCountryPath(locale: Locale, iso2: string): string | undefined {
  const country = slugs.find((c) => c.iso2 === iso2);
  if (country === undefined) {
    return undefined;
  }
  // eslint-disable-next-line security/detect-object-injection -- Locale is a closed three-member union, never external input.
  return `${localePath(locale)}/${COUNTRY_PATH_SEGMENT[locale]}/${country.slugs[locale]}`;
}

/** The address of the country by job type page this build has for `iso2` and the job type `key`, or undefined. */
export function builtRolePath(locale: Locale, iso2: string, key: string): string | undefined {
  const country = builtCountryPath(locale, iso2);
  const role = roles.find((r) => r.key === key);
  // eslint-disable-next-line security/detect-object-injection -- Locale is a closed three-member union, never external input.
  return country === undefined || role === undefined ? undefined : `${country}/${role.slugs[locale]}`;
}

/**
 * Whether this build knows the country and has no introduction for it: an unpublished country, kept out of the
 * "Other countries" chips. A country the build has never heard of is not known to be unpublished.
 */
export function builtCountryLacksIntro(iso2: string): boolean {
  return slugs.find((c) => c.iso2 === iso2)?.intro === false;
}
