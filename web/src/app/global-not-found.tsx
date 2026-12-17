// The export-wide 404 boundary (T041, FR-013, review cycle 2 finding 1).
//
// Replaces the old `src/app/not-found.tsx` re-export. That file sat
// outside both route-group root layouts — `(root)/layout.tsx` and
// `[locale]/layout.tsx` are the only two files importing
// `@/styles/globals.css` — so Next rendered it inside its own bare
// implicit root layout: no stylesheet, no theme-init, `<html>` with no
// `lang`. A top-level `app/layout.tsx` is not the fix: it would wrap
// every route including those two existing root layouts and produce
// nested `<html>` tags, the exact problem their comments already
// document.
//
// `global-not-found.tsx` (`next.config.ts`'s `experimental.globalNotFound`)
// is Next 16's dedicated mechanism for this: a self-contained document
// used ONLY for the export-wide `/_not-found` route, built outside the
// normal layout tree, so it cannot affect any other route. Confirmed
// from `next/dist/build/webpack/loaders/next-app-loader/index.js`:
// enabling the flag swaps the 404 route's `layout` slot for this file
// and leaves every other route's layout chain untouched. Next's own
// builtin fallback (`next/dist/client/components/builtin/global-not-found.js`)
// follows the same shape — a component with no props that renders its
// own `<html>`/`<body>` directly, ignoring `children` — so this file
// does too.
//
// Reuses `[locale]/not-found`'s content (not a duplicate): at build
// time there is no real request path, so it falls back to
// `DEFAULT_LOCALE` (English) for this one static document, then
// `usePathname` upgrades it to the right locale client-side once JS
// runs and the real browser path is known — the same mechanism that
// file's own comment documents. True per-prefix localization of a cold,
// JavaScript-disabled hit needs the CDN to route `/es/*` and `/pt/*`
// 404s to locale-specific documents; that is an edge concern
// (ARCHITECTURE §16 / the AWS lane), not something a single static HTML
// file can do, and is tracked as the mission's disclosed infra item.
import "@/styles/globals.css";

import { DEFAULT_LOCALE, localeToBcp47 } from "@/i18n/locales";

import NotFound from "./[locale]/not-found";

export default function GlobalNotFound(): React.ReactElement {
  return (
    <html lang={localeToBcp47(DEFAULT_LOCALE)} suppressHydrationWarning>
      <head>
        {/* See (root)/layout.tsx and [locale]/layout.tsx's comments: a plain tag, not next/script's beforeInteractive, keeps this script's CSP story to "script-src 'self'" with nothing inline. */}
        {/* eslint-disable-next-line @next/next/no-sync-scripts -- deliberately synchronous/blocking: must finish before first paint. See (root)/layout.tsx. */}
        <script src="/theme-init.js" />
      </head>
      <body>
        <NotFound />
      </body>
    </html>
  );
}
