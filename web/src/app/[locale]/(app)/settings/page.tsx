import { assertSupportedLocale } from "@/i18n/locales";

import { SettingsView } from "./settings-view";

/**
 * Settings (T094, FR-047). Built from `docs/design/pages/Settings.dc.html`: Account, Language and theme, and the
 * Privacy and Tokens link cards. The data rights (consents, device contact details, download, consent history,
 * delete) are on their own page, `/privacy-center` (v1-33), and the Privacy card links to it.
 *
 * Divergence from the design, recorded in `docs/design/checklists/Settings.md`: the "Email" card (daily digest,
 * minimum score) is not built, because the API has no field for either and the digest is F10, outside v0.
 */
export default async function SettingsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <SettingsView locale={locale} />;
}
