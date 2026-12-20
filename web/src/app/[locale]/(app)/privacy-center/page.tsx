import { assertSupportedLocale } from "@/i18n/locales";

import { PrivacyCenterView } from "./privacy-center-view";

/**
 * The Privacy center (F21, v1-33). Built from `docs/design/pages/Privacy.dc.html`, inside the signed-in route group,
 * whose layout already provides the shell, the `<main>` landmark and the `noindex` metadata.
 */
export default async function PrivacyCenterPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <PrivacyCenterView locale={locale} />;
}
