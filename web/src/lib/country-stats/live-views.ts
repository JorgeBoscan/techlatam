// What the countries index, the landing strip and the Coverage page draw, as pure functions of a document: the server
// calls them with the build's file (and passes the result as props) and the browser with a live answer, so both draw
// from one implementation (v1-67, after v1-64). Client-safe: slugs and counts only, through `country-routes.ts`; no
// Node built-ins, no `index.ts`.
import type { Locale } from "../../i18n/locales";
import { builtCountryPath } from "./country-routes";
import { boardName, type CoverageCompany, type CoverageFile, isCoverageEmpty } from "./coverage";
import { hasNumbers, isListed } from "./page-data";
import { byCount, sortCountriesForIndex } from "./sort-countries";
import type { CountryStats, ValidCountriesFile } from "./types";

/** How many country cards the landing shows (Main.dc.html: `hint-placeholder-count="8"`). */
export const LANDING_COUNTRY_COUNT = 8;

/** One country card. `path` is the page this build has for it, or null: plain text, never a dead link. */
export interface CountryCard {
  readonly iso2: string;
  readonly name: string;
  readonly jobs: number;
  /** Share of its jobs that publish a salary, 0 to 1. */
  readonly salaryShare: number;
  readonly path: string | null;
}

export interface IndexView {
  readonly hasNumbers: boolean;
  readonly cards: readonly CountryCard[];
}

const card = (locale: Locale, c: CountryStats): CountryCard => ({
  iso2: c.iso2,
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  name: c.names[locale],
  jobs: c.eligible_jobs,
  salaryShare: c.eligible_jobs === 0 ? 0 : c.salaried_jobs / c.eligible_jobs,
  path: builtCountryPath(locale, c.iso2) ?? null,
});

/** The countries index: the listed countries, most jobs first. */
export function indexView(file: ValidCountriesFile, locale: Locale): IndexView {
  const listed = file.countries.filter((c) => isListed(file, c));
  return { hasNumbers: hasNumbers(file), cards: sortCountriesForIndex(locale, listed).map((c) => card(locale, c)) };
}

export interface LandingStripView {
  /** The first `LANDING_COUNTRY_COUNT` of the index list. */
  readonly cards: readonly CountryCard[];
  /** Countries in the document that the strip leaves out ("+N more"). */
  readonly more: number;
}

export function landingStripView(file: ValidCountriesFile, locale: Locale): LandingStripView {
  const cards = indexView(file, locale).cards.slice(0, LANDING_COUNTRY_COUNT);
  return { cards, more: Math.max(0, file.countries.length - cards.length) };
}

export interface CoverageCountryRow {
  readonly iso2: string;
  readonly name: string;
  readonly jobs: number;
  /** Set only for a listed (published) country this build has a page for. */
  readonly path: string | null;
}

/** The Coverage page's countries: those with a job, most first; undefined when the document has no numbers at all. */
export function coverageCountriesView(
  file: ValidCountriesFile,
  locale: Locale,
): readonly CoverageCountryRow[] | undefined {
  if (!hasNumbers(file)) {
    return undefined;
  }
  return file.countries
    .filter((c) => c.eligible_jobs > 0)
    .sort(byCount(locale))
    .map((c) => ({
      iso2: c.iso2,
      // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
      name: c.names[locale],
      jobs: c.eligible_jobs,
      path: isListed(file, c) ? (builtCountryPath(locale, c.iso2) ?? null) : null,
    }));
}

export interface CoverageView {
  readonly generated: string;
  readonly total: number;
  readonly empty: boolean;
  readonly boards: readonly { readonly key: string; readonly name: string; readonly jobs: number }[];
  readonly companies: readonly CoverageCompany[];
}

/** The Coverage page's date, total, boards and companies. Company names are third-party text: plain text only. */
export function coverageView(file: CoverageFile): CoverageView {
  return {
    generated: file.generated,
    total: file.total_open_jobs,
    empty: isCoverageEmpty(file),
    boards: file.boards.map((b) => ({ key: b.key, name: boardName(b.key), jobs: b.open_jobs })),
    companies: file.companies,
  };
}
