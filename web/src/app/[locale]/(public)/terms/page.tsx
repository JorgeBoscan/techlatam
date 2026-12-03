import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { LegalPage, loadLegalDocument } from "../legal/legal-page";

// See ../privacy/page.tsx for why the two legal documents live at
// `/{locale}/privacy` and `/{locale}/terms` rather than under
// `/{locale}/legal/`.
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: loadLegalDocument("terms", locale).title,
    description: t(locale, "content", "legal.termsDescription"),
    pathSuffix: "/terms",
  });
}

export default async function TermsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return <LegalPage locale={locale} kind="terms" doc={loadLegalDocument("terms", locale)} />;
}
