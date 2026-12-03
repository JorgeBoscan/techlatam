import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

// General contact address used across the legal content files
// (web/content/legal/*.md: "Contact: hola@techlatam.dev"). There is no
// dedicated removal-request address yet, so "Remove my company" and
// "Support" both go to it for now — recorded in docs/DECISIONS.md and
// this WP's handover note, since the two links sharing one address is
// not obvious from the footer alone.
const CONTACT_EMAIL = "hola@techlatam.dev";

/**
 * Footer (F9, T033). Pushed to the bottom of a short page by the layout
 * wrapper's flex column (see (public)/layout.tsx), not by a fixed or
 * 100vh height — a mobile browser's toolbar changes the viewport height,
 * which breaks a 100vh-based approach.
 */
export function PublicFooter({ locale }: { readonly locale: Locale }): React.ReactElement {
  const root = localePath(locale);
  return (
    <footer className="border-t border-border bg-bg">
      <div className="mx-auto flex max-w-[1200px] flex-wrap items-center justify-between gap-4 px-5 py-7 text-sm text-muted sm:px-6">
        <span>{t(locale, "nav", "footer.tagline")}</span>
        {/* min-h-11 min-w-11 on every link below: WP23's tail sweep
            measured these at 20px tall, one (40px) also under 44px
            wide (NFR-003's 44px floor) — none had a sizing class at
            all. */}
        <nav aria-label={t(locale, "nav", "footer.navLabel")} className="flex flex-wrap gap-5">
          <a href={`${root}/sources`} className="inline-flex min-h-11 min-w-11 items-center hover:text-text">
            {t(locale, "nav", "footer.sources")}
          </a>
          <a href={`${root}/countries`} className="inline-flex min-h-11 min-w-11 items-center hover:text-text">
            {t(locale, "nav", "footer.countries")}
          </a>
          <a href={`${root}/privacy`} className="inline-flex min-h-11 min-w-11 items-center hover:text-text">
            {t(locale, "nav", "footer.privacy")}
          </a>
          <a href={`${root}/terms`} className="inline-flex min-h-11 min-w-11 items-center hover:text-text">
            {t(locale, "nav", "footer.terms")}
          </a>
          {/* Support contact is an email now; the PRD (F9) plans GitHub
              Issues once the code is public — switch this link then,
              not before. */}
          <a href={`mailto:${CONTACT_EMAIL}`} className="inline-flex min-h-11 min-w-11 items-center hover:text-text">
            {t(locale, "nav", "footer.removal")}
          </a>
          <a href={`mailto:${CONTACT_EMAIL}`} className="inline-flex min-h-11 min-w-11 items-center hover:text-text">
            {t(locale, "nav", "footer.support")}
          </a>
        </nav>
      </div>
    </footer>
  );
}
