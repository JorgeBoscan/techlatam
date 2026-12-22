import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { countryIn } from "@/i18n/country-locale";
import { t, tOptional } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { type CountryStats, hasCountryNumbers, isRolePublished } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { roleOf } from "@/lib/country-stats/roles";
import type { RoleFamily } from "@/lib/country-stats/types";

import { PageMain, pageTitleClass } from "../content-page";
import { BreakdownCard } from "../country/breakdown-card";
import { workModeRows } from "../country/breakdown-section";
import { CompaniesCard } from "../country/companies-card";
import { CountryPageCta } from "../country/cta";
import { NoNumbersCard } from "../no-numbers-card";
import { ChevronLeftIcon } from "./icons";
import { roleIntroParagraphs } from "./intro";
import { OtherLinks } from "./other-links";
import { countryPath } from "./role-path";
import { RoleStatCards } from "./role-stat-cards";
import { SalaryCard } from "./salary-card";
import { typeInSentence } from "./type-label";

/**
 * One country by job type page (F19, CountryRole.dc.html): the same aggregates as the country page, narrowed to one
 * job type, with a salary card by seniority. Server-rendered static HTML, readable with JavaScript off. Aggregates
 * only (C-001): counts, shares, US$ ranges and company names; never a job title, description or link to a job.
 */
export function CountryRolePageContent({
  locale,
  country,
  family,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
  readonly family: RoleFamily;
}): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  const countryName = country.names[locale];
  // eslint-disable-next-line security/detect-object-injection -- same as above.
  const typeName = typeInSentence(locale, family.labels[locale]);
  const inCountry = countryIn(locale, country.iso2, countryName);
  const updatedDate = formatDate(locale, new Date(`${country.updated}T00:00:00Z`), { timeZone: "UTC" });
  const intro = isRolePublished(country, family.key) ? roleIntroParagraphs(locale, country, family.key) : [];
  const countryHref = countryPath(locale, country);

  return (
    <PageMain>
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) },
          { label: t(locale, "nav", "header.countries"), href: `${localePath(locale)}/countries` },
          { label: countryName, href: countryHref },
          // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
          { label: family.labels[locale] },
        ]}
      />
      <header className="flex max-w-[820px] flex-col gap-3">
        <h1 className={pageTitleClass(44)}>
          {t(locale, "countries", "role.page.heading", { type: typeName, country: inCountry })}
        </h1>
        {intro.map((paragraph) => (
          <p key={paragraph.slice(0, 40)} className="m-0 text-[17px] leading-[1.6] text-muted">
            {paragraph}
          </p>
        ))}
        {hasCountryNumbers() ? (
          <p className="m-0 text-[13px] leading-[1.6] text-muted">
            {t(locale, "countries", "page.updated", { date: updatedDate })}
          </p>
        ) : null}
      </header>
      {hasCountryNumbers() ? (
        <RoleFigures locale={locale} country={country} family={family} typeName={typeName} inCountry={inCountry} />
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
      <a
        href={countryHref}
        className="inline-flex min-h-11 items-center gap-2 self-start text-[15px] font-semibold text-accent-text no-underline"
      >
        <ChevronLeftIcon />
        {t(locale, "countries", "role.back", { country: inCountry })}
      </a>
    </PageMain>
  );
}

/** Every figure on the page; shown only when the build has real country numbers. */
function RoleFigures({
  locale,
  country,
  family,
  typeName,
  inCountry,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
  readonly family: RoleFamily;
  readonly typeName: string;
  readonly inCountry: string;
}): React.ReactElement | null {
  const role = roleOf(country, family.key);
  if (role === undefined) {
    return null;
  }
  const file = countriesFile();
  return (
    <>
      <RoleStatCards
        locale={locale}
        role={role}
        typeName={typeName}
        description={tOptional(locale, "countries", `role.description.${family.key}`)}
        countryName={inCountry}
      />
      <div className="flex flex-wrap gap-4">
        <BreakdownCard
          heading={t(locale, "countries", "workMode.heading")}
          rows={workModeRows(locale, role.by_work_mode)}
          empty={t(locale, "countries", "roleFamily.empty")}
        />
        <SalaryCard
          locale={locale}
          typeName={typeName}
          countryName={inCountry}
          usdSalariedJobs={role.usd_salaried_jobs}
          bands={role.usd_salary_bands}
          seniorityBands={file.seniority_bands}
          minSalariedJobs={file.config.min_salaried_jobs}
        />
      </div>
      <div className="flex flex-wrap items-start gap-4">
        <CompaniesCard locale={locale} companies={role.top_companies} />
        <CountryPageCta locale={locale} />
      </div>
      <OtherLinks locale={locale} country={country} family={family} countryIn={inCountry} />
    </>
  );
}
