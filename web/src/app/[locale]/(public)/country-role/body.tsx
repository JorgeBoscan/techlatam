import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { countryIn } from "@/i18n/country-locale";
import { t, tOptional } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { builtCountryPath } from "@/lib/country-stats/country-routes";
import type { RoleView } from "@/lib/country-stats/page-data";

import { PageMain, pageTitleClass } from "../content-page";
import { BreakdownCard } from "../country/breakdown-card";
import { workModeRows } from "../country/breakdown-section";
import { CompaniesCard } from "../country/companies-card";
import { CountryPageCta } from "../country/cta";
import { updatedText } from "../country/messages";
import { NoNumbersCard } from "../no-numbers-card";
import { ChevronLeftIcon } from "./icons";
import { OtherLinks } from "./other-links";
import { RoleStatCards } from "./role-stat-cards";
import { SalaryCard } from "./salary-card";
import { typeInSentence } from "./type-label";

/** Every figure on the page; shown only when the file has real country numbers. */
function RoleFigures({
  locale,
  view,
  typeName,
  inCountry,
}: {
  readonly locale: Locale;
  readonly view: RoleView;
  readonly typeName: string;
  readonly inCountry: string;
}): React.ReactElement {
  return (
    <>
      <RoleStatCards
        locale={locale}
        view={view}
        typeName={typeName}
        description={tOptional(locale, "countries", `role.description.${view.key}`)}
        countryName={inCountry}
      />
      <div className="flex flex-wrap gap-4">
        <BreakdownCard
          locale={locale}
          heading={t(locale, "countries", "workMode.heading")}
          rows={workModeRows(locale, view.byWorkMode)}
          empty={t(locale, "countries", "roleFamily.empty")}
        />
        <SalaryCard locale={locale} typeName={typeName} countryName={inCountry} view={view} />
      </div>
      <div className="flex flex-wrap items-start gap-4">
        <CompaniesCard locale={locale} companies={view.companies} />
        <CountryPageCta locale={locale} />
      </div>
      <OtherLinks locale={locale} view={view} countryIn={inCountry} />
    </>
  );
}

/**
 * One country by job type page (F19, CountryRole.dc.html), drawn from a `RoleView`: the build's, as static HTML that
 * reads with JavaScript off, or the live answer's, in the browser (live-page.tsx); one component and one tree either
 * way, so a live answer updates the nodes the build drew. Aggregates only (C-001): counts, shares, US$ ranges and
 * company names; never a job title, description or link to a job.
 */
export function CountryRolePageBody({
  locale,
  view,
}: {
  readonly locale: Locale;
  readonly view: RoleView;
}): React.ReactElement {
  const typeName = typeInSentence(locale, view.label);
  const inCountry = countryIn(locale, view.iso2, view.name);
  const countryHref = builtCountryPath(locale, view.iso2);
  return (
    <PageMain>
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) },
          { label: t(locale, "nav", "header.countries"), href: `${localePath(locale)}/countries` },
          { label: view.name, ...(countryHref === undefined ? {} : { href: countryHref }) },
          { label: view.label },
        ]}
      />
      <header className="flex max-w-[820px] flex-col gap-3">
        <h1 className={pageTitleClass(44)}>
          {t(locale, "countries", "role.page.heading", { type: typeName, country: inCountry })}
        </h1>
        {view.intro.map((paragraph) => (
          <p key={paragraph.slice(0, 40)} className="m-0 text-[17px] leading-[1.6] text-muted">
            {paragraph}
          </p>
        ))}
        {view.numbers ? (
          <p className="m-0 text-[13px] leading-[1.6] text-muted">{updatedText(locale, view.updated)}</p>
        ) : null}
      </header>
      {view.numbers ? (
        <RoleFigures locale={locale} view={view} typeName={typeName} inCountry={inCountry} />
      ) : (
        <>
          <NoNumbersCard
            heading={t(locale, "countries", "noNumbers.heading")}
            body={t(locale, "countries", "noNumbers.body")}
          />
          <div className="flex flex-wrap items-start gap-4">
            <CountryPageCta locale={locale} />
          </div>
        </>
      )}
      {countryHref === undefined ? null : (
        <a
          href={countryHref}
          className="inline-flex min-h-11 items-center gap-2 self-start text-[15px] font-semibold text-accent-text no-underline"
        >
          <ChevronLeftIcon />
          {t(locale, "countries", "role.back", { country: inCountry })}
        </a>
      )}
    </PageMain>
  );
}
