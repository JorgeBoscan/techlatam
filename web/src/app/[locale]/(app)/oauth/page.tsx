import { Suspense } from "react";

import { Consent } from "@/components/app/oauth/consent";
import { assertSupportedLocale, type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

// Every page under `[locale]` exports these, or the static export drops its route (see `(app)/layout.tsx`).
export const dynamicParams = false;

export function generateStaticParams(): { locale: Locale }[] {
  return SUPPORTED_LOCALES.map((locale) => ({ locale }));
}

/**
 * The consent page an MCP client's sign-in lands on (FR-005). Inside the signed-in group, so a signed-out visitor is
 * sent to sign-in first; the group's layout supplies the shell, `<main>` and `noindex`. `Consent` reads the query
 * string (`?request=`), which a static export can only do on the client, under `Suspense`.
 */
export default async function OAuthPage({
  params,
}: Readonly<{
  params: Promise<{ locale: string }>;
}>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return (
    <Suspense>
      <Consent locale={locale} />
    </Suspense>
  );
}
