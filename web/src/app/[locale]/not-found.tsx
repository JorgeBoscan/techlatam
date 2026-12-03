"use client";

import { usePathname } from "next/navigation";

import { PublicFooter } from "@/components/public/footer";
import { PublicHeader } from "@/components/public/header";
import { t } from "@/i18n/dictionaries";
import { DEFAULT_LOCALE, isSupportedLocale, type Locale, localePath } from "@/i18n/locales";

/**
 * The localized 404 (T041, FR-013), from `docs/design/pages/NotFound.dc.html`:
 * eyebrow, heading, body, a "Go home" link and a nav to the other public
 * pages, inside the full public shell (`PublicHeader`/`PublicFooter`, the
 * same components the rest of `(public)/` uses — this file sits outside
 * that route group, so the shell is composed here by hand rather than
 * inherited from `(public)/layout.tsx`, which only wraps routes actually
 * inside it).
 *
 * A Client Component, not a Server Component reading `params`: Next's
 * `not-found.tsx` is never given route params, in any rendering mode —
 * confirmed from `next/dist/server/app-render/create-component-tree.js`
 * (`createElement(Component, null)`, unconditionally). `usePathname`
 * is the documented workaround, and it is read during the server render
 * pass too, not only after hydration — the same mechanism
 * `PublicHeader` already relies on (it is itself a Client Component,
 * and `web/e2e/specs/public-shell.spec.ts`'s JavaScript-disabled check
 * already proves content built this way reaches the page with no
 * script running).
 *
 * `noindex` (T041 validation) is set directly in the JSX below rather
 * than through Next's `metadata` export, which a `"use client"` module
 * cannot have: React 19's native document-metadata hoisting (a `<meta>`
 * anywhere in the tree is lifted into `<head>`) covers it instead, and
 * works during the server render pass the same way `usePathname` does.
 * Next also auto-injects its own `noindex` tag whenever this file is
 * actually used as a not-found boundary (the Next docs: "injects a
 * `<meta name="robots" content="noindex" />` tag") — this one is kept
 * anyway so the check in `not-found.test.tsx` has something to assert
 * that does not depend on Next's internal routing having triggered.
 *
 * What this file covers, and what it cannot (edge case, both WP
 * sub-objectives 3 and T041's "status code" edge case): a path under a
 * *valid* locale that matches no route renders this, localized, whenever
 * there is a Next process actually handling the request (`next dev`,
 * `next start`, or any SSR deployment) — the case `make e2e` exercises.
 * A true static export (`output: export`) has no such process at
 * request time: the host serves whichever single `404.html` the build
 * produced. `web/src/app/not-found.tsx` re-exports this component as the
 * export-wide 404 boundary, so that one document is this shell (English,
 * since there is no real request path for `usePathname` to read during
 * that one build-time render, upgraded client-side once JS runs), not
 * Next's unlocalized built-in fallback — and the *status code* that
 * document is served with is still the CDN's configuration
 * (ARCHITECTURE §16/the AWS lane), never decided by this file. An
 * unsupported locale prefix (`/fr/…`) never reaches this file at all:
 * `[locale]/layout.tsx`'s own `notFound()` call throws one level above
 * it, so Next falls back to its built-in, unlocalized 404 — "somewhere
 * sane" for a path this app has no locale to render in, not a gap in
 * this file.
 */
export default function NotFound(): React.ReactElement {
  const pathname = usePathname();
  const locale = localeFromPathname(pathname);
  const root = localePath(locale);
  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <title>{t(locale, "content", "notFound.title")}</title>
      <meta name="robots" content="noindex, nofollow" />
      <PublicHeader locale={locale} />
      <main id="main-content" className="flex-1">
        <div className="mx-auto flex max-w-[620px] flex-col items-center gap-4 px-5 py-20 text-center sm:px-6">
          <span className="text-[13px] font-bold uppercase tracking-[0.08em] text-accent-text">
            {t(locale, "content", "notFound.eyebrow")}
          </span>
          <h1 className="font-display text-[clamp(30px,6.5vw,42px)] font-bold tracking-tight text-text">
            {t(locale, "content", "notFound.heading")}
          </h1>
          <p className="text-[17px] leading-relaxed text-muted">{t(locale, "content", "notFound.body")}</p>
          <a
            href={root}
            className="mt-2 inline-flex min-h-12 items-center rounded-[12px] bg-accent px-5 py-3.5 font-semibold text-inverse-text"
          >
            {t(locale, "content", "notFound.home")}
          </a>
          <nav
            aria-label={t(locale, "content", "notFound.linksLabel")}
            className="flex flex-wrap justify-center gap-5 pt-4 text-sm text-muted"
          >
            <a href={`${root}/sources`} className="hover:text-text">
              {t(locale, "nav", "footer.sources")}
            </a>
            <a href={`${root}/how-it-works`} className="hover:text-text">
              {t(locale, "nav", "header.howItWorks")}
            </a>
            <a href={`${root}/faq`} className="hover:text-text">
              {t(locale, "nav", "header.faq")}
            </a>
          </nav>
        </div>
      </main>
      <PublicFooter locale={locale} />
    </div>
  );
}

/**
 * `/fr/anything` never reaches this function (see file comment): it
 * only ever sees a supported locale segment, or a build-time render
 * with no real path at all, which is the `DEFAULT_LOCALE` fallback
 * below.
 */
function localeFromPathname(pathname: string | null): Locale {
  const segment = pathname?.split("/")[1];
  return segment !== undefined && isSupportedLocale(segment) ? segment : DEFAULT_LOCALE;
}
