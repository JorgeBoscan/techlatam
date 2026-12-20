import type { Metadata } from "next";

import { MinimalHeader } from "@/components/app/shell/minimal-header";
import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { pageTitleClass } from "../(public)/content-page";

/**
 * The maintenance page (T041, FR-014). A static page the cost kill switch points the site at (ARCHITECTURE §16, decision
 * 34: "the maintenance page keeps a header with only working options").
 *
 * It sits directly under `[locale]/`, beside `account-deleted/`, not in `(public)`: that layout wraps every page in
 * `PublicHeader` and `PublicFooter`, which carry "How it works", "Countries" and "Connect your AI", none of which does
 * anything while paused (and a second header stacked on this page's own). Only the path string `/maintenance` is keyed
 * elsewhere (sitemap, robots, routes, the kill-switch allowlist), never the route group.
 *
 * The header is `MinimalHeader`, as docs/design/pages/Maintenance.dc.html draws it: the logo and, on the right, the
 * avatar menu for a browser that holds a saved sign-in, "Sign in" otherwise. Its state comes from what this browser saved
 * at its last sign-in (the stored session and the display hint), never from the API (DECISIONS 2026-12-02 and
 * 2026-12-20). The menu rows are Settings, Privacy center, Admin (admins only) and Sign out (PRD line 382; the kill
 * switch's allowlist keeps the admin routes open while paused). Since v1-33 the Privacy center is where consents, export
 * and delete account live; its routes (`GET /v1/me`, `GET /v1/me/consents`, export, delete) are allowlisted, so it works
 * while paused; only its Consents switch is left out, because `GET /v1/ai-run` is not.
 *
 * Zero requests to our API (T041 validation, v1-44): the page itself fetches nothing and its header's client code is
 * static assets of this site, so no request reaches the API host in any state (`public-content.spec.ts`). There is no
 * theme or locale menu: neither is one of the paused-safe options T041 lists.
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
  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <MinimalHeader locale={locale} />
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
