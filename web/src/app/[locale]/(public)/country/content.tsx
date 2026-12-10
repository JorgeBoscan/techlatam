import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { countryIn } from "@/i18n/country-locale";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { type CountryStats, hasCountryNumbers, isPublished } from "@/lib/country-stats";

import { PageMain, pageTitleClass } from "../content-page";
import { NoNumbersCard } from "../no-numbers-card";
import { BreakdownSection } from "./breakdown-section";
import { CompaniesCard } from "./companies-card";
import { CountryPageCta } from "./cta";
import { countryIntroParagraphs } from "./intro";
import { OtherCountries } from "./other-countries";
import { StatCardsRow } from "./stat-cards-row";

/**
 * The full country page (F19/T045, Country.dc.html): every aggregate in the HTML, no client-side fetch, readable with
 * JavaScript disabled — a plain server component rendering static content from `country` (web/fixtures/countries.json,
 * build time only). Aggregates only (C-003): counts, shares and company names, never a job title or link.
 */
export function CountryPageContent({
  locale,
  country,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
}): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  const countryName = country.names[locale];
  // timeZone: "UTC" pins the render to the fixture's UTC date regardless of the
  // builder's local zone — without it Intl formats in system time and UTC
  // midnight shifts to the previous day west of UTC.
  const updatedDate = formatDate(locale, new Date(`${country.updated}T00:00:00Z`), { timeZone: "UTC" });
  // Only published countries are required to carry an intro file
  // (route-helpers.tsx's build-time check); an unpublished country
  // stays reachable by direct URL (F19) but has no content to read.
  const intro = isPublished(country) ? countryIntroParagraphs(country.iso2, locale) : [];

  return (
    <PageMain>
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) },
          { label: t(locale, "nav", "header.countries"), href: `${localePath(locale)}/countries` },
          { label: countryName },
        ]}
      />
      <header className="flex max-w-[820px] flex-col gap-3">
        <h1 className={pageTitleClass(44)}>
          {t(locale, "countries", "page.heading", { country: countryIn(locale, country.iso2, countryName) })}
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
        <CountryFigures locale={locale} country={country} />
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

/** Every figure on the page; shown only when the build has real country numbers. */
function CountryFigures({
  locale,
  country,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
}): React.ReactElement {
  return (
    <>
      <StatCardsRow locale={locale} country={country} />
      <BreakdownSection locale={locale} country={country} />
      <div className="flex flex-wrap items-start gap-4">
        <CompaniesCard locale={locale} companies={country.top_companies} />
        <CountryPageCta locale={locale} />
      </div>
      <OtherCountries locale={locale} country={country} />
    </>
  );
}
