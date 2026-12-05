import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { allCountries } from "@/lib/country-stats";
import { type Coverage, isCoverageEmpty } from "@/lib/country-stats/coverage";

import { CARD_CLASS, CARD_HEADING_CLASS, PageMain, pageTitleClass } from "../content-page";
import { CountryPageCta } from "../country/cta";
import { StatCard } from "../country/stat-card";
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
            count={t(locale, "coverage", "boards.jobsCount", { count: formatNumber(locale, board.open_jobs) })}
          />
        ))}
      </ul>
    </CoverageCard>
  );
}

function EmptyState({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className={`${CARD_CLASS} gap-2`}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "coverage", "empty.heading")}</h2>
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "coverage", "empty.body")}</p>
    </div>
  );
}

function Stats({
  locale,
  data,
  countries,
}: {
  readonly locale: Locale;
  readonly data: Coverage;
  readonly countries: number;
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
      {stat("countries", countries)}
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
          <Stats locale={locale} data={data} countries={countries.length} />
          <div className="flex flex-wrap items-start gap-4">
            <CountriesCard locale={locale} countries={countries} />
            <BoardsCard locale={locale} data={data} />
          </div>
          <CompaniesCard locale={locale} companies={data.companies} />
        </>
      )}
      <Cta locale={locale} />
    </PageMain>
  );
}
