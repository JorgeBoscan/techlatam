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

// Shape-only (no fs): this module is imported by `locale-menu.tsx`, a
// client component (the T047 slug-mapping seam), and a `node:fs` import
// anywhere in that graph breaks Turbopack's client bundler outright
// ("the chunking context does not support external modules"). The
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

export type { CountryStats, TopCompany } from "./types";

/** Every country in the fixture, published and unpublished (routes must still be generated for both — F19). */
export function allCountries(): readonly CountryStats[] {
  return file.countries;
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
  return file.countries.filter(isPublished);
}

/** Looks a country up by its slug in one locale. Used by route generation and the 404 path. */
export function findBySlug(locale: Locale, slug: string): CountryStats | undefined {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return file.countries.find((c) => c.slugs[locale] === slug);
}

/**
 * Cross-locale slug mapping (T047): given a country's slug in one
 * locale, returns its slug in another. Exported for
 * `src/components/shell/locale-menu.tsx`'s `mapPathForLocale`, which
 * left this exact seam (see that file's "Seam for WP09" comment) —
 * a string-replace of the locale prefix alone would 404 on a country
 * page, since slugs differ per locale (decision row 44).
 */
export function mapCountrySlugForLocale(fromLocale: Locale, slug: string, toLocale: Locale): string | undefined {
  const country = findBySlug(fromLocale, slug);
  // eslint-disable-next-line security/detect-object-injection -- toLocale: Locale is a closed three-member union, never external input.
  return country?.slugs[toLocale];
}

/**
 * The URL segment after the locale prefix for each locale's country
 * route (ARCHITECTURE §12.2's three shapes). Config, not a slug — see
 * country-route.ts for the folders that use it.
 */
export const COUNTRY_PATH_SEGMENT: Record<Locale, string> = {
  en: "tech-jobs",
  es: "empleos-tecnologia",
  pt: "vagas-tecnologia",
};
