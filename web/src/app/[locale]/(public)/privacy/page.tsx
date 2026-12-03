import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { LegalPage, loadLegalDocument } from "../legal/legal-page";

// The privacy policy lives at `/{locale}/privacy`, not
// `/{locale}/legal/privacy`: that is the URL WP07's footer links to and
// the one `web/content/legal/terms.en.md` §9 itself points at
// ("[Privacy policy](/en/privacy)"). The shared rendering lives in
// ../legal/, which is this WP's authoritative surface; only the two
// route files sit outside it, so the published URLs match the links
// already in the repository. See this WP's handover note.
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: loadLegalDocument("privacy", locale).title,
    description: t(locale, "content", "legal.privacyDescription"),
    pathSuffix: "/privacy",
  });
}

export default async function PrivacyPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return <LegalPage locale={locale} kind="privacy" doc={loadLegalDocument("privacy", locale)} />;
}
