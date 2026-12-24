// What a country page and a country by job type page read from a countries file, as pure functions of that file:
// the build's (the server render) or the live answer's (the browser render). The server and the browser draw the same
// components from these, so which sections show, which rows and in which order never depend on which file it is.
// Client-safe: it reads no file and holds no name, link or company name of its own.
import type { Locale } from "@/i18n/locales";

import { builtCountryLacksIntro } from "./country-routes";
import { CHIP_COUNT, sortCountriesForIndex } from "./sort-countries";
import type {
  BandRange,
  CountryStats,
  Percentiles,
  RoleFamily,
  RoleStats,
  SalaryRanges,
  TopCompany,
  ValidCountriesFile,
} from "./types";

/** The percentage width of a bar: the row's share of the card's total, one decimal. */
export const share = (count: number, total: number): number =>
  total === 0 ? 0 : Math.round((count / total) * 1000) / 10;

/** Whether the file has numbers to show: at least one country with an eligible job. */
export function hasNumbers(file: ValidCountriesFile): boolean {
  return file.countries.some((c) => c.eligible_jobs > 0);
}

export function countryOf(file: ValidCountriesFile, iso2: string): CountryStats | undefined {
  return file.countries.find((c) => c.iso2 === iso2);
}

/** data-model.md invariant 3: salary ranges render only when salaried_jobs >= config.min_salaried_jobs. */
export function showsSalary(
  file: ValidCountriesFile,
  country: Pick<CountryStats, "salaried_jobs" | "salary_ranges">,
): boolean {
  return country.salaried_jobs >= file.config.min_salaried_jobs && country.salary_ranges !== undefined;
}

/** A job type with one country's figures for it. */
export interface CountryRole {
  readonly family: RoleFamily;
  readonly stats: RoleStats;
}

/** The country's job types by `eligible_jobs`, most first; ties keep the file's taxonomy order. */
export function rolesByCount(file: ValidCountriesFile, country: CountryStats): readonly CountryRole[] {
  return file.role_families
    .flatMap((family) => {
      const stats = country.roles[family.key];
      return stats === undefined ? [] : [{ family, stats }];
    })
    .sort((a, b) => b.stats.eligible_jobs - a.stats.eligible_jobs);
}

/**
 * Whether a country is listed (a chip, an index card, a landing card): at least `min_jobs` eligible jobs, and not a
 * country this build knows to have no introduction (unpublished). The one rule for every live list.
 */
export function isListed(file: ValidCountriesFile, country: Pick<CountryStats, "iso2" | "eligible_jobs">): boolean {
  return country.eligible_jobs >= file.config.min_jobs && !builtCountryLacksIntro(country.iso2);
}

/** The "Other countries" chips: the other listed countries, the biggest first, at most `CHIP_COUNT`. */
export function otherCountries(locale: Locale, file: ValidCountriesFile, iso2: string): CountryStats[] {
  const shown = file.countries.filter((c) => c.iso2 !== iso2 && isListed(file, c));
  return sortCountriesForIndex(locale, shown).slice(0, CHIP_COUNT);
}

/** The countries, other than `iso2`, with at least one job of the type `key`, the most first. */
export function otherCountriesWithRole(file: ValidCountriesFile, iso2: string, key: string): CountryStats[] {
  // eslint-disable-next-line security/detect-object-injection -- key is the page's own job type, never a request.
  const jobs = (c: CountryStats): number => c.roles[key]?.eligible_jobs ?? 0;
  return file.countries.filter((c) => c.iso2 !== iso2 && jobs(c) > 0).sort((a, b) => jobs(b) - jobs(a));
}

/**
 * The maintainer's switch (pending his answer, 2026-12-24): does the live answer change whether a page's introduction
 * shows? `false`: no, the introduction shows exactly where the build showed it. `true`: it shows whenever the answer's
 * country (or job type) has `min_jobs` jobs, as a rebuild would. Flip this one constant.
 */
export const LIVE_INTRO_FOLLOWS_ANSWER = false;

/** The page's own introduction (hand-written, no numbers in it): its text when the build has one, and whether the build showed it. */
export interface Intro {
  readonly text: readonly string[];
  readonly built: boolean;
}

/** Whether the introduction shows: the build's visibility, or the answer's threshold when it is allowed to decide. */
export function introShown(
  built: boolean,
  jobs: number,
  minJobs: number,
  follows: boolean = LIVE_INTRO_FOLLOWS_ANSWER,
): boolean {
  return follows ? jobs >= minJobs : built;
}

/** A country or job type to name and, when this build has its page, link. */
export interface Named {
  readonly iso2: string;
  readonly name: string;
}

interface Block {
  readonly jobs: number;
  readonly salariedJobs: number;
  readonly english: number;
  readonly split: RoleStats["employment_split"];
  readonly byWorkMode: RoleStats["by_work_mode"];
  readonly companies: readonly TopCompany[];
}

const blockOf = (b: CountryStats | RoleStats): Block => ({
  jobs: b.eligible_jobs,
  salariedJobs: b.salaried_jobs,
  english: b.english_required_share,
  split: b.employment_split,
  byWorkMode: b.by_work_mode,
  companies: b.top_companies,
});

/**
 * Everything the country page draws, ready to render and nothing else (so it is small enough to ride in the page's own
 * data): the build's, from the server, or the live answer's, in the browser. The same function builds both.
 */
export interface CountryView extends Block {
  readonly iso2: string;
  readonly name: string;
  readonly updated: string;
  readonly numbers: boolean;
  readonly intro: readonly string[];
  /** The salary range, or null when `salaried_jobs` is under `min_salaried_jobs` (the card then says so). */
  readonly salary: SalaryRanges | null;
  readonly roles: readonly { readonly key: string; readonly label: string; readonly jobs: number }[];
  readonly chips: readonly Named[];
}

/** Which page to draw: its country, its language, its introduction, and (for a test) the intro switch's setting. */
export interface PageRef {
  readonly iso2: string;
  readonly locale: Locale;
  readonly intro: Intro;
  readonly follows?: boolean;
}

export function countryView(
  file: ValidCountriesFile,
  { iso2, locale, intro, follows }: PageRef,
): CountryView | undefined {
  const country = countryOf(file, iso2);
  if (country === undefined) {
    return undefined;
  }
  return {
    ...blockOf(country),
    iso2,
    // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
    name: country.names[locale],
    updated: country.updated,
    numbers: hasNumbers(file),
    intro: introShown(intro.built, country.eligible_jobs, file.config.min_jobs, follows) ? intro.text : [],
    salary: showsSalary(file, country) ? (country.salary_ranges ?? null) : null,
    roles: rolesByCount(file, country).map((r) => ({
      key: r.family.key,
      // eslint-disable-next-line security/detect-object-injection -- same as above.
      label: r.family.labels[locale],
      jobs: r.stats.eligible_jobs,
    })),
    // eslint-disable-next-line security/detect-object-injection -- same as above.
    chips: otherCountries(locale, file, iso2).map((c) => ({ iso2: c.iso2, name: c.names[locale] })),
  };
}

/** Everything the country by job type page draws; see `CountryView`. */
export interface RoleView extends Block {
  readonly iso2: string;
  readonly key: string;
  /** The country's name. */
  readonly name: string;
  /** The job type's label. */
  readonly label: string;
  readonly updated: string;
  readonly numbers: boolean;
  readonly intro: readonly string[];
  /** US$ salaried jobs of the type in the country. */
  readonly usdJobs: number;
  /** The typical US$ range, or null when there is no range or no band to draw. */
  readonly range: Percentiles | null;
  readonly bands: Readonly<Record<string, BandRange>> | undefined;
  readonly seniority: readonly { readonly key: string; readonly label: string }[];
  readonly minSalariedJobs: number;
  readonly otherCountries: readonly Named[];
  readonly otherTypes: readonly { readonly key: string; readonly label: string }[];
}

export function roleView(
  file: ValidCountriesFile,
  key: string,
  { iso2, locale, intro, follows }: PageRef,
): RoleView | undefined {
  const country = countryOf(file, iso2);
  // eslint-disable-next-line security/detect-object-injection -- key is the page's own job type, never a request.
  const role = country?.roles[key];
  const family = file.role_families.find((f) => f.key === key);
  if (country === undefined || role === undefined || family === undefined) {
    return undefined;
  }
  const hasBands = Object.keys(role.usd_salary_bands ?? {}).length > 0;
  return {
    ...blockOf(role),
    iso2,
    key,
    // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
    name: country.names[locale],
    // eslint-disable-next-line security/detect-object-injection -- same as above.
    label: family.labels[locale],
    updated: country.updated,
    numbers: hasNumbers(file),
    intro: introShown(intro.built, role.eligible_jobs, file.config.min_jobs, follows) ? intro.text : [],
    usdJobs: role.usd_salaried_jobs,
    range: hasBands ? (role.usd_salary_range ?? null) : null,
    bands: role.usd_salary_bands,
    // eslint-disable-next-line security/detect-object-injection -- same as above.
    seniority: file.seniority_bands.map((b) => ({ key: b.key, label: b.labels[locale] })),
    minSalariedJobs: file.config.min_salaried_jobs,
    // eslint-disable-next-line security/detect-object-injection -- same as above.
    otherCountries: otherCountriesWithRole(file, iso2, key).map((c) => ({ iso2: c.iso2, name: c.names[locale] })),
    // The taxonomy order, as the render draws it.
    // eslint-disable-next-line security/detect-object-injection -- same as above.
    otherTypes: file.role_families.filter((f) => f.key !== key).map((f) => ({ key: f.key, label: f.labels[locale] })),
  };
}
