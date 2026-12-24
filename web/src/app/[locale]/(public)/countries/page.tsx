import type { Metadata } from "next";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatPercent } from "@/i18n/format";
import { assertSupportedLocale, localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, hasCountryNumbers, publishedCountries } from "@/lib/country-stats";
import { sortCountriesForIndex } from "@/lib/country-stats/sort-countries";
import { pageMetadata } from "@/lib/seo/metadata";

import { PageMain, pageTitleClass } from "../content-page";
import { NoNumbersCard } from "../no-numbers-card";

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
    <PageMain gap="gap-5">
      <h1 className={pageTitleClass(40)}>{t(locale, "landing", "countries.heading")}</h1>
      <p className="m-0 text-[16px] leading-[1.6] text-muted">{t(locale, "countries", "index.intro")}</p>
      <a
        href={`${localePath(locale)}/coverage`}
        className="inline-flex min-h-11 items-center self-start text-[14px] text-accent-text underline"
      >
        {t(locale, "coverage", "links.fromCountries")}
      </a>
      {hasCountryNumbers() ? null : (
        <NoNumbersCard
          heading={t(locale, "countries", "noNumbers.heading")}
          body={t(locale, "countries", "noNumbers.indexBody")}
        />
      )}
      <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(240px,1fr))]">
        {countries.map((country) => (
          <a
            key={country.iso2}
            // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
            href={`${localePath(locale)}/${COUNTRY_PATH_SEGMENT[locale]}/${country.slugs[locale]}`}
            className="box-border flex flex-col gap-1.5 rounded-[12px] border border-border p-4 text-text"
          >
            {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
            <strong className="text-[16px]">{country.names[locale]}</strong>
            <span className="text-[13px] text-muted">
              {tPlural(locale, "countries", "index.jobsCount", country.eligible_jobs)} ·{" "}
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
    </PageMain>
  );
}
