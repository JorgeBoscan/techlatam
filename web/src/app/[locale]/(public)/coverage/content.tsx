import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t, tPlural } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { allCountries, hasCountryNumbers } from "@/lib/country-stats";
import { type Coverage, isCoverageEmpty } from "@/lib/country-stats/coverage";

import { PageMain, pageTitleClass } from "../content-page";
import { CountryPageCta } from "../country/cta";
import { StatCard } from "../country/stat-card";
import { NoNumbersCard } from "../no-numbers-card";
import { CompaniesCard } from "./companies-card";
import { CountriesCard } from "./countries-card";
import { CoverageCard, CoverageRow } from "./coverage-card";

function Header({
  locale,
  generated,
  empty,
}: {
  readonly locale: Locale;
  readonly generated: string;
  readonly empty: boolean;
}): React.ReactElement {
  // timeZone: "UTC" pins the render to the file's UTC date regardless of the builder's zone (as the country page does).
  const date = formatDate(locale, new Date(`${generated}T00:00:00Z`), { timeZone: "UTC" });
  // Maintainer, 2026-12-05: with no figures there is no last update to show; keep "Updated daily".
  const updated = empty ? t(locale, "coverage", "updatedNoDate") : t(locale, "coverage", "updated", { date });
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

function Cta({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className="flex flex-wrap items-start gap-4">
      <CountryPageCta locale={locale} />
    </div>
  );
}

function BoardsCard({ locale, data }: { readonly locale: Locale; readonly data: Coverage }): React.ReactElement {
  return (
    <CoverageCard heading={t(locale, "coverage", "boards.heading")}>
      <ul className="m-0 list-none p-0">
        {data.boards.map((board) => (
          <CoverageRow
            key={board.key}
            name={data.boardName(board.key)}
            count={tPlural(locale, "coverage", "boards.jobsCount", board.open_jobs)}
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
  data,
  countries,
}: {
  readonly locale: Locale;
  readonly data: Coverage;
  /** Undefined when the build has no real country numbers (a deploy, until `stats` writes countries). */
  readonly countries: number | undefined;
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
      {stat("total", data.total_open_jobs)}
      {countries === undefined ? null : stat("countries", countries)}
      {stat("boards", data.boards.length)}
      {stat("companies", data.companies.length)}
    </div>
  );
}

/**
 * The Coverage page (PRD F9). Two states, both built at export time: data, and empty (no boards and no companies:
 * a message and the call to action, no stats, no lists). Never a job title, description or link; board and company
 * names are third-party text, shown as plain text only.
 */
export function CoveragePageContent({
  locale,
  data,
}: {
  readonly locale: Locale;
  readonly data: Coverage;
}): React.ReactElement {
  const countries = allCountries().filter((c) => c.eligible_jobs > 0);
  // No real country numbers in this build (a deploy, until `stats` writes countries): no country stat or rows.
  const withCountries = hasCountryNumbers();
  const empty = isCoverageEmpty(data);
  return (
    <PageMain>
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) },
          { label: t(locale, "coverage", "breadcrumb") },
        ]}
      />
      <Header locale={locale} generated={data.generated} empty={empty} />
      {empty ? (
        <EmptyState locale={locale} />
      ) : (
        <>
          <Stats locale={locale} data={data} countries={withCountries ? countries.length : undefined} />
          <div className="flex flex-wrap items-start gap-4">
            {withCountries ? <CountriesCard locale={locale} countries={countries} /> : null}
            <BoardsCard locale={locale} data={data} />
          </div>
          <CompaniesCard locale={locale} companies={data.companies} />
        </>
      )}
      <Cta locale={locale} />
    </PageMain>
  );
}
