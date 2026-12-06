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

import countriesData from "../../../fixtures/countries.json";
import type { Locale } from "../../i18n/locales";
import type { CountriesFile, CountryStats } from "./types";
import { formatViolations, validateConfig, validateCountriesFile } from "./validate";

const file = countriesData as unknown as CountriesFile;

// Shape-only (no fs). Server-only: client components import `country-routes.ts`
// instead (slugs only), so the country numbers and company names never reach a
// client bundle; don't import this module from a "use client" file. The
// filesystem-dependent published-intro check (T043 step 6) runs
// separately, build-only, in `src/app/[locale]/(public)/country/
// route-helpers.tsx` — see validate-intro.ts's header comment.
function assertValidAtModuleLoad(
  data: CountriesFile,
): asserts data is CountriesFile & { config: NonNullable<CountriesFile["config"]> } {
  const violations = [...validateCountriesFile(data), ...validateConfig(data)];
  if (violations.length > 0) {
    throw new Error(`web/fixtures/countries.json is invalid:\n${formatViolations(violations)}`);
  }
}

assertValidAtModuleLoad(file);

const config = file.config;

export { COUNTRY_PATH_SEGMENT, mapCountrySlugForLocale } from "./country-routes";
export type { CountryStats, TopCompany } from "./types";

/**
 * Whether this build has real country numbers. Not yet in a deploy build: `stats` does not write
 * countries.json, and web/fixtures/countries.json is invented test data, so a deploy (DEPLOY_BUILD=1) builds
 * every country with no numbers: unpublished (noindex, out of the sitemap), "No numbers yet" on its page, and
 * no country rows on the Coverage page (maintainer, 2026-12-05). Local, test and e2e builds use the fixture.
 */
// ponytail: switches on DEPLOY_BUILD alone; read a COUNTRIES_STATS_FILE here once `stats countries` exists.
export function hasCountryNumbers(): boolean {
  return process.env.DEPLOY_BUILD !== "1";
}

function withoutNumbers(country: CountryStats): CountryStats {
  return {
    iso2: country.iso2,
    names: country.names,
    slugs: country.slugs,
    updated: country.updated,
    eligible_jobs: 0,
    by_work_mode: {},
    by_role_family: {},
    top_companies: [],
    salaried_jobs: 0,
    english_required_share: 0,
    employment_split: { employee: 0, contractor: 0 },
  };
}

/** Every country, published and unpublished (routes must still be generated for both — F19). */
export function allCountries(): readonly CountryStats[] {
  return hasCountryNumbers() ? file.countries : file.countries.map(withoutNumbers);
}

/** The day the aggregates were computed (shown as the index's "last updated"). */
export function generatedDate(): string {
  return file.generated;
}

/** data-model.md invariant 3: published iff eligible_jobs >= config.min_jobs. The one and only definition. */
export function isPublished(country: Pick<CountryStats, "eligible_jobs">): boolean {
  return country.eligible_jobs >= config.min_jobs;
}

/** data-model.md invariant 3: salary ranges render only when salaried_jobs >= config.min_salaried_jobs. */
export function hasSalaryRanges(country: Pick<CountryStats, "salaried_jobs" | "salary_ranges">): boolean {
  return country.salaried_jobs >= config.min_salaried_jobs && country.salary_ranges !== undefined;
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
