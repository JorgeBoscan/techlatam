import "@/styles/globals.css";

import type { Metadata } from "next";

import { fontVariableClasses } from "@/fonts/fonts";
import { brandIcons } from "@/lib/seo/brand-icons";
import { siteOrigin } from "@/lib/seo/site";

export const metadata: Metadata = {
  ...brandIcons,
  // Without it Next resolves the sharing image (`opengraph-image.tsx`) and `twitter:image` against
  // `http://localhost:3000`; same origin, from the same place, as `[locale]/layout.tsx`.
  metadataBase: new URL(siteOrigin()),
};

/**
 * Root of the bare `/` tree only (T016). `/` has no locale yet, so this
 * is a second, independent Next.js "root layout" alongside
 * `src/app/[locale]/layout.tsx` — Next supports multiple root layouts
 * via route groups precisely for this case (two trees that each need
 * their own `<html>`); the `(root)` group keeps the URL at `/` while
 * giving this tree its own `<html lang="en" className={fontVariableClasses} suppressHydrationWarning>`. A single shared
 * `app/layout.tsx` above both trees was tried first and produces two
 * nested `<html>` tags in the exported HTML — invalid, and the browser
 * silently keeps only one — which is why this split exists.
 */
export default function RootGroupLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>): React.ReactElement {
  return (
    <html lang="en" className={fontVariableClasses} suppressHydrationWarning>
      <head>
        {/* See src/app/[locale]/layout.tsx's comment: a plain tag, not next/script's beforeInteractive, keeps this script's CSP story to "script-src 'self'" with nothing inline. */}
        {/* eslint-disable-next-line @next/next/no-sync-scripts -- deliberately synchronous/blocking: must finish before first paint. See [locale]/layout.tsx. */}
        <script src="/theme-init.js" />
      </head>
      <body>{children}</body>
    </html>
  );
}
