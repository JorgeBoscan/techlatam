import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale, localePath } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { pageTitleClass } from "../(public)/content-page";

/**
 * The maintenance page (T041, FR-014). A static page the cost kill
 * switch points the site at (ARCHITECTURE §16, decision 34: "the
 * maintenance page keeps a header with only working options").
 *
 * WP23 ITEM 2 (run 4): moved here from `(public)/maintenance/` — a
 * sibling of `(public)` and `(app)`, directly under `[locale]/`, the
 * same place `account-deleted/page.tsx` already sits and for the same
 * reason (see that file's own comment). `(public)/layout.tsx`
 * unconditionally wraps every page it contains in `PublicHeader` and
 * `PublicFooter`; this page then built its own second, reduced header
 * in its body, so a real visit rendered two stacked headers with two
 * "Sign in" links — confirmed with Playwright before this move
 * (`public-content.spec.ts`'s header test hit a strict-mode violation:
 * `locator('header')` resolved two elements). Moving the page out of
 * `(public)` removes the first header entirely rather than trying to
 * make two headers agree. Checked before moving it (not assumed): no
 * other file resolves this route by its folder/route-group location —
 * `sitemap.ts`, `robots` exclusions, `routes.ts` and the kill-switch
 * allowlist in `settings-data-rights.spec.ts` (now the Privacy center's) all key off the path
 * string `/maintenance`, never the group it lives in.
 *
 * Deliberately NOT `PublicHeader`/`PublicFooter` (now the only header on
 * this page, not a redundant second one): those carry "How it works",
 * "Countries" and "Connect your AI" — exactly the items T041 says must
 * be absent, because none of them does anything while paused. This page
 * builds its own minimal header instead, from
 * `docs/design/pages/Maintenance.dc.html`'s structure (wordmark, one
 * header row) with its signed-in account menu replaced: that design
 * assumes a known session (an avatar, a dropdown with Settings/Privacy
 * center/Sign out) which would need a session fetch to render correctly
 * for a visitor — exactly the dynamic data this page may not have ("the
 * maintenance page must not depend on the API at all"). The two links
 * below work for a visitor and a signed-in user alike, which is also
 * what PRD's "Sign in for visitors" resolves to for a visitor and
 * "Settings and your data" for someone signed in (PRD §16/F21, ARCHITECTURE §16's allowlist). Since v1-33 that link
 * goes to the Privacy center (`/privacy-center`): the page is static, and the routes it needs (`GET /v1/me`,
 * `GET /v1/me/consents`, export, delete) are the allowlisted data-rights routes, so it works while the service is
 * paused; only its Consents switch is left out then, because `GET /v1/ai-run` is not allowlisted.
 *
 * open: the maintainer approved Maintenance.dc.html's avatar header on 2026-12-19, to be built from the browser's saved
 * sign-in, without an email line, in the next mission. Until then this page keeps its interim inline header (wordmark
 * plus the Sign in and Settings links), as decided in DECISIONS 2026-12-02: the page must not depend on the API.
 * `MinimalHeader` (`web/src/components/app/shell/minimal-header.tsx`) is built but rendered nowhere.
 *
 * Zero network requests (T041 validation): no client component, no
 * data fetching, no theme or locale menu (both are optional UI this
 * page does not need, not one of the four paused-safe options T041
 * lists) — just the two links and the text.
 */
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "content", "maintenance.title"),
    description: t(locale, "content", "maintenance.description"),
    // Not a search surface at all (T053 step 5): no canonical, no
    // alternates, same as a signed-in route.
    noindex: true,
  });
}

export default async function MaintenancePage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  const root = localePath(locale);
  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <header className="border-b border-border bg-bg">
        <div className="mx-auto flex max-w-[1200px] flex-wrap items-center justify-between gap-4 px-5 py-3.5 sm:px-6">
          <span className="font-display text-[22px] font-bold tracking-tight text-text">
            tech<span className="text-accent-text">latam</span>
          </span>
          <nav
            aria-label={t(locale, "content", "maintenance.headerLabel")}
            className="flex flex-wrap gap-5 text-[15px] font-medium"
          >
            {/* inline-flex min-h-11 min-w-11 items-center: WP23's tail
                sweep measured these at ~17-20px tall (below NFR-003's
                44px floor). */}
            <a
              href={`${root}/sign-in`}
              className="inline-flex min-h-11 min-w-11 items-center text-muted hover:text-text"
            >
              {t(locale, "nav", "header.signIn")}
            </a>
            <a
              href={`${root}/privacy-center`}
              className="inline-flex min-h-11 min-w-11 items-center text-muted hover:text-text"
            >
              {t(locale, "content", "maintenance.settings")}
            </a>
          </nav>
        </div>
      </header>
      {/* Maintenance.dc.html: a full-height centred column, min height 640, padding 48/24, gap 16, no cards. */}
      <main className="box-border flex min-h-[640px] leading-[normal] flex-1 flex-col items-center justify-center gap-4 px-6 py-12 text-center">
        <h1 className={pageTitleClass(36)}>{t(locale, "content", "maintenance.heading")}</h1>
        <p className="m-0 text-[16px] leading-[1.6] text-muted">{t(locale, "content", "maintenance.body")}</p>
        <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "content", "maintenance.rights")}</p>
        <p className="m-0 text-[14px] leading-[1.6] text-muted">
          {t(locale, "content", "maintenance.contact")} hola@techlatam.dev
        </p>
      </main>
    </div>
  );
}
