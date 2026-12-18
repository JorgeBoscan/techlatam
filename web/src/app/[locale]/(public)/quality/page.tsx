import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { quality } from "@/lib/quality/quality-source";
import { pageMetadata } from "@/lib/seo/metadata";

import { QualityPageContent } from "./content";

export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "quality", "title"),
    description: t(locale, "quality", "description"),
    pathSuffix: "/quality",
  });
}

/** The Quality page (v1-35): the release quality numbers, read from `evals/*.json` at build time. Aggregates only. */
export default async function QualityPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return <QualityPageContent locale={locale} data={quality()} />;
}
