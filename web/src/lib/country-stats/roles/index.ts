// The job types of the figures file and each country's figures for one (v1-52). Server-only, like index.ts: it reads
// the build's countries file. "Published" is not decided here; see `isRolePublished` in ../index.ts.
import type { Locale } from "../../../i18n/locales";
import { countriesFile } from "../countries-source";
import { type CountryRole, rolesByCount as rolesInFile } from "../page-data";
import type { CountryStats, RoleFamily, RoleStats } from "../types";

/** Every job type, in the file's (taxonomy) order. */
export function roleFamilies(): readonly RoleFamily[] {
  return countriesFile().role_families;
}

/** The country's figures for one job type; the validator guarantees an entry for every job type. */
export function roleOf(country: CountryStats, key: string): RoleStats | undefined {
  // eslint-disable-next-line security/detect-object-injection -- key comes from the file's own role_families, never a request.
  return country.roles[key];
}

export type { CountryRole } from "../page-data";

/** The country's job types by `eligible_jobs`, most first; ties keep the taxonomy order. */
export function rolesByCount(country: CountryStats): readonly CountryRole[] {
  return rolesInFile(countriesFile(), country);
}

/** Looks a job type up by its slug in one locale (route generation and the 404 path). */
export function roleBySlug(locale: Locale, slug: string): RoleFamily | undefined {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return roleFamilies().find((r) => r.slugs[locale] === slug);
}
