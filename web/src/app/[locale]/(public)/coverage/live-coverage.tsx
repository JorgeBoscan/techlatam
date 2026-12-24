"use client";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import {
  coverageCountriesView,
  type CoverageCountryRow,
  type CoverageView,
  coverageView,
} from "@/lib/country-stats/live-views";
import { useLiveCountries, useLiveCoverage } from "@/lib/country-stats/use-live-list";

import { pageTitleClass } from "../content-page";
import { StatCard } from "../country/stat-card";
import { NoNumbersCard } from "../no-numbers-card";
import { CompaniesCard } from "./companies-card";
import { CountriesCard } from "./countries-card";
import { CoverageCard, CoverageRow } from "./coverage-card";

function Header({ locale, view }: { readonly locale: Locale; readonly view: CoverageView }): React.ReactElement {
  // timeZone: "UTC" pins the render to the file's UTC date regardless of the builder's zone (as the country page does).
  const date = formatDate(locale, new Date(`${view.generated}T00:00:00Z`), { timeZone: "UTC" });
  // Maintainer, 2026-12-05: with no figures there is no last update to show.
  const updated = view.empty ? t(locale, "coverage", "updatedNoDate") : t(locale, "coverage", "updated", { date });
  return (
    <header className="flex max-w-[820px] flex-col gap-3">
      <h1 className={pageTitleClass(40)}>{t(locale, "coverage", "heading")}</h1>
      <p className="m-0 text-[17px] leading-[1.6] text-muted">{t(locale, "coverage", "intro")}</p>
      <p className="m-0 text-[13px] leading-[1.6] text-muted">{updated}</p>
      <a
        href={`${localePath(locale)}/quality`}
        className="inline-flex min-h-11 items-center self-start text-[14px] text-accent-text underline"
      >
        {t(locale, "quality", "coverageLink")}
      </a>
    </header>
  );
}

function BoardsCard({ locale, view }: { readonly locale: Locale; readonly view: CoverageView }): React.ReactElement {
  return (
    <CoverageCard heading={t(locale, "coverage", "boards.heading")}>
      <ul className="m-0 list-none p-0">
        {view.boards.map((board) => (
          <CoverageRow
            key={board.key}
            name={board.name}
            count={tPlural(locale, "coverage", "boards.jobsCount", board.jobs)}
          />
        ))}
      </ul>
    </CoverageCard>
  );
}

function EmptyState({ locale }: { readonly locale: Locale }): React.ReactElement {
  return <NoNumbersCard heading={t(locale, "coverage", "empty.heading")} body={t(locale, "coverage", "empty.body")} />;
}

function Stats({
  locale,
  view,
  countries,
}: {
  readonly locale: Locale;
  readonly view: CoverageView;
  /** Undefined when there are no country numbers (a deploy, until `stats` writes countries). */
  readonly countries: readonly CoverageCountryRow[] | undefined;
}): React.ReactElement {
  const stat = (key: "total" | "countries" | "boards" | "companies", value: number): React.ReactElement => (
    <StatCard
      value={formatNumber(locale, value)}
      label={t(locale, "coverage", `stats.${key}.label`)}
      note={t(locale, "coverage", `stats.${key}.note`)}
    />
  );
  return (
    <div className="flex flex-wrap gap-4">
      {stat("total", view.total)}
      {countries === undefined ? null : stat("countries", countries.length)}
      {stat("boards", view.boards.length)}
      {stat("companies", view.companies.length)}
    </div>
  );
}

/**
 * The Coverage page between its breadcrumbs and its call to action: the date, the stats and the three lists. Two
 * states: data, and empty (no boards and no companies: a message, no stats, no lists). Never a job title, description
 * or link; board and company names are third-party text, shown as plain text only.
 */
export function CoverageBody({
  locale,
  view,
  countries,
}: {
  readonly locale: Locale;
  readonly view: CoverageView;
  readonly countries: readonly CoverageCountryRow[] | undefined;
}): React.ReactElement {
  return (
    <>
      <Header locale={locale} view={view} />
      {view.empty ? (
        <EmptyState locale={locale} />
      ) : (
        <>
          <Stats locale={locale} view={view} countries={countries} />
          <div className="flex flex-wrap items-start gap-4">
            {countries === undefined ? null : <CountriesCard locale={locale} rows={countries} />}
            <BoardsCard locale={locale} view={view} />
          </div>
          <CompaniesCard locale={locale} companies={view.companies} />
        </>
      )}
    </>
  );
}

/**
 * The Coverage page, built with `build` and `buildCountries`. Two live answers, each gated on the day of the data its
 * part was built from: the coverage answer (date, total, boards, companies) on `build.generated`, and the countries
 * answer (the countries card and stat) on `countriesGenerated`, the countries file's day, not the coverage file's. Each
 * part updates on its own, in place; an answer that does not apply leaves its part as built.
 */
export function LiveCoverage({
  locale,
  build,
  buildCountries,
  countriesGenerated,
}: {
  readonly locale: Locale;
  readonly build: CoverageView;
  readonly buildCountries: readonly CoverageCountryRow[] | undefined;
  readonly countriesGenerated: string;
}): React.ReactElement {
  const liveCoverage = useLiveCoverage(build.generated);
  const liveCountries = useLiveCountries(countriesGenerated);
  return (
    <CoverageBody
      locale={locale}
      view={liveCoverage === null ? build : coverageView(liveCoverage)}
      countries={liveCountries === null ? buildCountries : coverageCountriesView(liveCountries, locale)}
    />
  );
}
