import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { coverage } from "@/lib/country-stats/coverage-source";
import { pageMetadata } from "@/lib/seo/metadata";

import { CoveragePageContent } from "./content";

export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "coverage", "title"),
    description: t(locale, "coverage", "description"),
    pathSuffix: "/coverage",
  });
}

/**
 * The Coverage page (PRD F9): open-job counts per country, job board and company, from `coverage.json` (written by
 * `cmd/stats`, read at build time through `country-stats`) and `countries.json`. Aggregates only, no client fetch:
 * every number is in the HTML. Sources, Countries and Country `.dc.html` give the design; no render of this page exists.
 */
export default async function CoveragePage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return <CoveragePageContent locale={locale} data={coverage()} />;
}
