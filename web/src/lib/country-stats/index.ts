// The public route group's ONLY data-access module (eslint.config.mjs's
// "A public page or component must not reach job data" boundary: that
// rule blocks `@/lib/queries/*`, and `country-stats` is the carve-out
// it leaves open). Every export here is deliberately job-shape-free —
// `CountryStats` (types.ts) has no title, description or URL field — so
// there is no way for a public page to accidentally render a job even
// by misuse of this module.
//
// "Published" has exactly one definition, here (T044): route generation
// (country/[slug] pages), the index listing, the per-page robots
// directive and WP11's sitemap all call `isPublished`/`publishedCountries`
// instead of re-deriving the threshold themselves. Grep for `min_jobs`/
// `min_salaried_jobs` outside `fixtures/countries.json` and this
// directory — there should be no other hit.

import type { Locale } from "../../i18n/locales";
import { countriesFile } from "./countries-source";
import { hasNumbers, showsSalary } from "./page-data";
import type { CountryStats } from "./types";
import { hasIntro, hasRoleIntro } from "./validate-intro";

// Server-only, and build-time: the countries file is read from disk in a deploy build (countries-source.ts).
// Don't import this module from a "use client" file: it holds every name, link and company name, and reads the
// country introductions from disk too (validate-intro.ts), since they are part of publication. Client components
// import `country-routes.ts` (slugs only). The live swap (v1-64, maintainer 2026-12-24) draws the page in the
// browser from the answer of `/v1/public/countries`: the page components and `page-data.ts` take a countries file as
// an argument and import nothing from here, so the build's numbers and company names never reach a client bundle;
// names come only from the answer at run time.

export { COUNTRY_PATH_SEGMENT } from "./country-routes";
export type { CountryStats, TopCompany } from "./types";

/**
 * Whether this build has country numbers to show: at least one country with an eligible job. A deploy build
 * reads the file `stats countries` wrote (COUNTRIES_STATS_FILE); with no jobs yet, or no country list, it has
 * none, so every country page says "No numbers yet", the Coverage page drops its country stat and rows, and the
 * landing drops its countries band (maintainer, 2026-12-05). Local, test and e2e builds use the fixture.
 */
export function hasCountryNumbers(): boolean {
  return hasNumbers(countriesFile());
}

/** Every country, published and unpublished (routes must still be generated for both — F19). */
export function allCountries(): readonly CountryStats[] {
  return countriesFile().countries;
}

/** The day the aggregates were computed (shown as the index's "last updated"). */
export function generatedDate(): string {
  return countriesFile().generated;
}

/**
 * data-model.md invariant 3: published iff eligible_jobs >= config.min_jobs AND the country has its introduction
 * in all three locales (maintainer, 2026-12-06). The one and only definition.
 */
export function isPublished(country: Pick<CountryStats, "eligible_jobs" | "iso2">): boolean {
  return country.eligible_jobs >= countriesFile().config.min_jobs && hasIntro(country.iso2);
}

/**
 * A country by job type page is published iff the job type has `min_jobs` eligible jobs in that country AND an
 * introduction (the type's own, or the country's override) in all three locales (v1-52, FR-006). The one and
 * only definition: the page's robots directive, the sitemap and route generation all call it.
 */
export function isRolePublished(country: Pick<CountryStats, "iso2" | "roles">, key: string): boolean {
  // eslint-disable-next-line security/detect-object-injection -- key comes from the file's own role_families, never a request.
  const jobs = country.roles[key]?.eligible_jobs ?? 0;
  return jobs >= countriesFile().config.min_jobs && hasRoleIntro(country.iso2, key);
}

/** data-model.md invariant 3: salary ranges render only when salaried_jobs >= config.min_salaried_jobs. */
export function hasSalaryRanges(country: Pick<CountryStats, "salaried_jobs" | "salary_ranges">): boolean {
  return showsSalary(countriesFile(), country);
}

/** Published countries only (the index listing, the sitemap). */
export function publishedCountries(): readonly CountryStats[] {
  return allCountries().filter(isPublished);
}

/** Looks a country up by its slug in one locale. Used by route generation and the 404 path. */
export function findBySlug(locale: Locale, slug: string): CountryStats | undefined {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return allCountries().find((c) => c.slugs[locale] === slug);
}

/**
 * Cross-locale slug mapping for the server (route generation, hreflang), from the countries file itself, so it
 * covers every country the build has. Client components use `country-routes.ts`'s, from country-slugs.json.
 */
export function mapCountrySlugForLocale(fromLocale: Locale, slug: string, toLocale: Locale): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- toLocale: Locale is a closed three-member union, never external input.
  return findBySlug(fromLocale, slug)?.slugs[toLocale];
}
