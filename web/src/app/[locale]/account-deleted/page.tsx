import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale, localePath } from "@/i18n/locales";

/**
 * The post-deletion farewell (T096). Deliberately a sibling of `(app)`
 * and `(public)`, not a page inside either: it renders after
 * `useDeleteAccount` has cleared the whole query cache and the session
 * is gone, so it must never attempt an authenticated request (T096's
 * edge case: "a 401 loop on the farewell page is a poor last
 * impression"). A page inside `(app)` inherits `AppShellProviders` →
 * `SessionProvider` → `GET /v1/me`, which is exactly that request; a
 * page inside `(public)` inherits the public header/footer, built for a
 * visitor who might sign in, which is the wrong framing here. This page
 * makes no API call of any kind — it is pure static markup, reached by
 * `delete-account.tsx`'s `window.location.href`.
 *
 * Not in this WP's listed `owned_files`, which name only the `(app)`
 * `settings`/`profile` trees and `components/app/account/**` — but
 * nothing else could sensibly own "where the delete flow lands after
 * success". Recorded as an out-of-map addition in `docs/DECISIONS.md`
 * and this WP's handover note, the same pattern WP12 used for
 * `dictionaries.ts`/`namespaces.ts`.
 *
 * Inherits `[locale]/layout.tsx`'s `generateStaticParams` — it
 * introduces no new dynamic segment of its own, so it needs none here
 * (same as `(public)/sign-in/page.tsx`).
 */
export default async function AccountDeletedPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-bg p-8 text-center text-text">
      <h1 className="font-display text-2xl font-bold">{t(locale, "settings", "settings.deleted.title")}</h1>
      <p className="max-w-md text-muted">{t(locale, "settings", "settings.deleted.body")}</p>
      {/* inline-flex min-h-11 items-center: WP23's tail sweep measured
          this at ~20px tall (below NFR-003's 44px floor). */}
      <a href={localePath(locale)} className="inline-flex min-h-11 items-center text-sm font-medium text-accent-text">
        {t(locale, "settings", "settings.deleted.home")}
      </a>
    </div>
  );
}
