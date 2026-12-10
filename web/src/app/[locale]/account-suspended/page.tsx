import type { Metadata } from "next";

import { SuspendedNotice } from "@/components/providers/suspended-notice";
import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "common", "suspended.heading"),
    description: t(locale, "common", "suspended.body"),
    noindex: true, // a system-state page, not a search surface
  });
}

/**
 * Where a banned account lands once its hosted sign-in session has ended (v0-38): the hosted logout returns here
 * (registered on the app client, infra/modules/auth). A sibling of `(app)` and `(public)` like `account-deleted`:
 * static markup that reads no session and makes no API call, because the session is gone by now. The notice is the
 * existing one, unchanged.
 */
export default async function AccountSuspendedPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return <SuspendedNotice locale={assertSupportedLocale(rawLocale)} insideMain={false} />;
}
