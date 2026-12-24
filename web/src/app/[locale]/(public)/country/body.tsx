import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { countryIn } from "@/i18n/country-locale";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import type { CountryView } from "@/lib/country-stats/page-data";

import { PageMain, pageTitleClass } from "../content-page";
import { NoNumbersCard } from "../no-numbers-card";
import { BreakdownSection } from "./breakdown-section";
import { CompaniesCard } from "./companies-card";
import { CountryPageCta } from "./cta";
import { updatedText } from "./messages";
import { OtherCountries } from "./other-countries";
import { StatCardsRow } from "./stat-cards-row";

/**
 * The whole country page (F19/T045, Country.dc.html), drawn from a `CountryView`: the build's, as static HTML that
 * reads with JavaScript off, or the live answer's, in the browser (live-page.tsx). One component and one tree either
 * way, so a live answer updates the very nodes the build drew: numbers, rows, order, sections and the date, with the
 * heading, the breadcrumbs and the open or closed state of "more job types" left alone. Aggregates only (C-003):
 * counts, shares and company names, never a job title or link.
 */
export function CountryPageBody({
  locale,
  view,
}: {
  readonly locale: Locale;
  readonly view: CountryView;
}): React.ReactElement {
  return (
    <PageMain>
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) },
          { label: t(locale, "nav", "header.countries"), href: `${localePath(locale)}/countries` },
          { label: view.name },
        ]}
      />
      <header className="flex max-w-[820px] flex-col gap-3">
        <h1 className={pageTitleClass(44)}>
          {t(locale, "countries", "page.heading", { country: countryIn(locale, view.iso2, view.name) })}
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
        <>
          <StatCardsRow locale={locale} view={view} />
          <BreakdownSection locale={locale} view={view} />
          <div className="flex flex-wrap items-start gap-4">
            <CompaniesCard locale={locale} companies={view.companies} />
            <CountryPageCta locale={locale} />
          </div>
          <OtherCountries locale={locale} chips={view.chips} />
        </>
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
    </PageMain>
  );
}
