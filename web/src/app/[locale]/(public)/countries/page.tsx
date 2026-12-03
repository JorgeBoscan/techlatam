import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber, formatPercent } from "@/i18n/format";
import { assertSupportedLocale, localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, generatedDate, publishedCountries } from "@/lib/country-stats";
import { pageMetadata } from "@/lib/seo/metadata";

import { sortCountriesForIndex } from "./sort-countries";

export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "countries", "index.title"),
    description: t(locale, "countries", "index.intro"),
    pathSuffix: "/countries",
  });
}

/**
 * The countries index (T046/F19): one per language, listing published
 * countries only (`publishedCountries()` — the single derivation,
 * T044). No client-side fetch: every number is rendered at build time.
 */
export default async function CountriesIndexPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);
  const countries = sortCountriesForIndex(locale, publishedCountries());

  return (
    <div className="mx-auto flex max-w-[1200px] flex-col gap-7 px-5 py-10 sm:px-6">
      <header className="flex flex-col gap-2">
        <h1 className="font-display text-[clamp(28px,5.5vw,38px)] leading-[1.1] font-bold tracking-tight text-text">
          {t(locale, "landing", "countries.heading")}
        </h1>
        <p className="text-base text-muted">{t(locale, "countries", "index.intro")}</p>
        <p className="text-sm text-muted">
          {t(locale, "countries", "index.updated", {
            // timeZone: "UTC" pins the render to the fixture's UTC date regardless of
            // the builder's local zone — see country/content.tsx for the same fix.
            date: formatDate(locale, new Date(`${generatedDate()}T00:00:00Z`), { timeZone: "UTC" }),
          })}
        </p>
      </header>
      <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(240px,1fr))]">
        {countries.map((country) => (
          <a
            key={country.iso2}
            // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
            href={`${localePath(locale)}/${COUNTRY_PATH_SEGMENT[locale]}/${country.slugs[locale]}`}
            className="flex flex-col gap-1 rounded-[12px] border border-border bg-surface px-4.5 py-4"
          >
            {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
            <strong className="text-base font-semibold text-text">{country.names[locale]}</strong>
            <span className="text-sm text-muted">
              {t(locale, "countries", "index.jobsCount", { count: formatNumber(locale, country.eligible_jobs) })} ·{" "}
              {t(locale, "countries", "index.publishSalary", {
                percent: formatPercent(
                  locale,
                  country.eligible_jobs === 0 ? 0 : country.salaried_jobs / country.eligible_jobs,
                ),
              })}
            </span>
          </a>
        ))}
      </div>
    </div>
  );
}
