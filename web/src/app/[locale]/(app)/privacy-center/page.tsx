import { assertSupportedLocale } from "@/i18n/locales";

import { PrivacyCenterView } from "./privacy-center-view";

/**
 * The Privacy center (F21, v1-33). Built from `docs/design/pages/Privacy.dc.html`, inside the signed-in route group,
 * whose layout already provides the shell, the `<main>` landmark and the `noindex` metadata.
 *
 * Not built, as the record says (`docs/design/checklists/Privacy.md`): the CV tailoring and CV statistics switches
 * (those features don't exist yet, so their consent can't be given), and the contact-detail fields and "Save on this
 * device" (the CV read puts the contact details on the device itself).
 */
export default async function PrivacyCenterPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <PrivacyCenterView locale={locale} />;
}
