import { assertSupportedLocale } from "@/i18n/locales";

import { SettingsView } from "./settings-view";

/**
 * Settings (T094, FR-047). Built from `docs/design/pages/Settings.dc.html`.
 *
 * Divergence from the design, recorded here and in `docs/DECISIONS.md`:
 * the design's "Privacy" card is a bare link out to a full Privacy
 * centre page ("Consents, download, pause, delete"). That page is out of
 * scope for v0 (PRD §12.1: only download and delete ship) — there is
 * nothing at `Privacy.dc.html`'s URL to link to, and building one just to
 * hold a link would be the "second page nobody asked for" this mission's
 * conventions warn against. The two rights that do ship live directly on
 * this page instead, under `id="data-rights"` — the anchor WP12's account
 * menu already points at (`accountMenuLinks`'s own comment in
 * `nav-items.ts`) — and the design's "Email" card (daily digest) is
 * likewise out of scope (no F21/F2 requirement covers it in this
 * mission) and is not built.
 */
export default async function SettingsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return (
    <div className="mx-auto flex max-w-[800px] flex-col gap-6 px-5 py-8 sm:px-6">
      <SettingsView locale={locale} />
    </div>
  );
}
