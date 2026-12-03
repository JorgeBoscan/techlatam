import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { type CountryStats, isPublished } from "@/lib/country-stats";

import { CountryBreadcrumbs } from "./breadcrumbs";
import { BreakdownSection } from "./breakdown-section";
import { CompaniesCard } from "./companies-card";
import { CountryPageCta } from "./cta";
import { countryIntroParagraphs } from "./intro";
import { StatCardsRow } from "./stat-cards-row";

/**
 * The full country page (F19/T045): every aggregate in the HTML, no
 * client-side fetch, readable with JavaScript disabled — this is a
 * plain server component rendering static content from `country`
 * (web/fixtures/countries.json, build time only).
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
    <div className="mx-auto flex max-w-[1000px] flex-col gap-7 px-5 py-10 sm:px-6">
      <CountryBreadcrumbs locale={locale} countryName={countryName} />
      <header className="flex flex-col gap-2">
        <h1 className="font-display text-[clamp(28px,5.5vw,38px)] leading-[1.1] font-bold tracking-tight text-text">
          {t(locale, "countries", "page.heading", { country: countryName })}
        </h1>
        {intro.map((paragraph) => (
          <p key={paragraph.slice(0, 40)} className="text-base text-muted">
            {paragraph}
          </p>
        ))}
        <p className="text-sm text-muted">{t(locale, "countries", "page.updated", { date: updatedDate })}</p>
      </header>
      <StatCardsRow locale={locale} country={country} />
      <BreakdownSection locale={locale} country={country} />
      <CompaniesCard locale={locale} companies={country.top_companies} />
      <CountryPageCta locale={locale} />
    </div>
  );
}
