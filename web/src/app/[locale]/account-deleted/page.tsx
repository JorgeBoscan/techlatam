import { PublicFooter } from "@/components/public/footer";
import { PublicHeader } from "@/components/public/header";
import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale, localePath } from "@/i18n/locales";

/**
 * The post-deletion farewell (T096). Deliberately a sibling of `(app)`
 * and `(public)`, not a page inside either: it renders after
 * `useDeleteAccount` has cleared the whole query cache and the session
 * is gone, so it must never attempt an authenticated request (T096's
 * edge case: "a 401 loop on the farewell page is a poor last
 * impression"). A page inside `(app)` inherits `AppShellProviders` →
 * `SessionProvider` → `GET /v1/me`, which is exactly that request. This
 * page makes no API call of any kind — it is static markup, reached by
 * `delete-account.tsx`'s `window.location.href`.
 *
 * The visitor is signed out by now, so the page wears the public shell (`PublicHeader`/`PublicFooter`, neither of
 * which reads the API) and the type scale of the design's message page (NotFound.dc.html): a centred 80 px block, the
 * 36 px heading (30 on a phone, switching at 641 px), a 16 px sentence and the 48 px accent button. No design file
 * draws this page.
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
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <PublicHeader locale={locale} />
      <main id="main-content" className="flex-1">
        <div className="mx-auto w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-10">
          <div className="flex flex-col items-center gap-4 py-20 text-center">
            <h1 className="m-0 font-display text-[30px] font-bold leading-[1.1] tracking-[-0.02em] text-text min-[641px]:text-[36px]">
              {t(locale, "settings", "settings.deleted.title")}
            </h1>
            <p className="m-0 text-base leading-[1.6] text-muted">{t(locale, "settings", "settings.deleted.body")}</p>
            <a
              href={localePath(locale)}
              className="box-border inline-flex min-h-12 items-center justify-center rounded-[12px] border border-accent bg-accent px-5 py-[13px] text-[15px] font-semibold text-inverse-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text"
            >
              {t(locale, "settings", "settings.deleted.home")}
            </a>
          </div>
        </div>
      </main>
      <PublicFooter locale={locale} />
    </div>
  );
}
