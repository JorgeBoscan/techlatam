import { assertSupportedLocale } from "@/i18n/locales";

import { SettingsView } from "./settings-view";

/**
 * Settings (T094, FR-047). Built from `docs/design/pages/Settings.dc.html`: Account, Language and theme, the
 * Privacy and Tokens link cards, and the two data rights.
 *
 * Divergences from the design, recorded in `docs/design/checklists/Settings.md`:
 * - The "Privacy" card's link goes to the data-rights card below (`#data-rights`), the same place the account
 *   menu's "Privacy center" goes: the full Privacy center is out of scope for v0 (PRD §12.1; only download and
 *   delete ship), so there is no page of that name to open, and its sentence names only what ships.
 * - The "Email" card (daily digest, minimum score) is not built: the API has no field for either, and the digest
 *   is F10, outside v0.
 */
export default async function SettingsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <SettingsView locale={locale} />;
}
