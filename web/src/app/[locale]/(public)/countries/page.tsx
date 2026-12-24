import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale, localePath } from "@/i18n/locales";
import { generatedDate } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { indexView } from "@/lib/country-stats/live-views";
import { pageMetadata } from "@/lib/seo/metadata";

import { PageMain, pageTitleClass } from "../content-page";
import { LiveCountriesIndex } from "./live-index";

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
 * The countries index (T046/F19): one per language, listing published countries only. The title, intro and links are
 * built here; the cards are built into the HTML and, after hydration, follow a newer live answer (live-index.tsx).
 */
export default async function CountriesIndexPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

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
      <LiveCountriesIndex locale={locale} build={indexView(countriesFile(), locale)} generated={generatedDate()} />
    </PageMain>
  );
}
