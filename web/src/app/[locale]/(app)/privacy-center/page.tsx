import { assertSupportedLocale } from "@/i18n/locales";

import { PrivacyCenterView } from "./privacy-center-view";

/**
 * The Privacy center (F21, v1-33). Built from `docs/design/pages/Privacy.dc.html`, inside the signed-in route group,
 * whose layout already provides the shell, the `<main>` landmark and the `noindex` metadata.
 *
 * Not built, as the record says (`docs/design/checklists/Privacy.md`): the CV statistics switch (F15 doesn't exist yet).
 */
export default async function PrivacyCenterPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <PrivacyCenterView locale={locale} />;
}
