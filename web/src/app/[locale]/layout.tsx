import "@/styles/globals.css";

import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { fontVariableClasses } from "@/fonts/fonts";
import { t } from "@/i18n/dictionaries";
import { isSupportedLocale, type Locale, localeToBcp47, SUPPORTED_LOCALES } from "@/i18n/locales";
import { brandIcons } from "@/lib/seo/brand-icons";
import { siteOrigin } from "@/lib/seo/site";

// Only the three supported locales get a static page; everything else
// (e.g. /fr/anything) has no generated file and 404s on the export
// (T016). `dynamicParams = false` makes that explicit instead of
// implicit in "there's no server to fall back to" — later nested
// layouts under [locale] must each export generateStaticParams too, or
// static export silently drops their routes (checked here, not there).
export const dynamicParams = false;

export function generateStaticParams(): { locale: Locale }[] {
  return SUPPORTED_LOCALES.map((locale) => ({ locale }));
}

export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = requireLocale((await params).locale);
  return {
    title: t(locale, "common", "siteName"),
    ...brandIcons,
    // T053/T056: without this, Next resolves every relative URL a
    // descendant page's metadata produces (most visibly the
    // `opengraph-image.tsx` file-convention image) against
    // `http://localhost:3000` instead of the configured site origin —
    // a silent build warning, not an error, so it's easy to ship. Set
    // once here (Next's own recommended pattern: the root layout), from
    // the same `lib/seo/site.ts` every other absolute URL in this app
    // uses — never a second, independently hardcoded domain.
    metadataBase: new URL(siteOrigin()),
  };
}

/**
 * Root of the `/[locale]/...` tree (T016) — the second independent
 * Next.js root layout alongside `src/app/(root)/layout.tsx`; see that
 * file's comment for why there are two. `pt` here is deliberately the
 * bare path-prefix spelling; `localeToBcp47` supplies the full `pt-BR`
 * tag for `lang` where Portuguese needs the region (`en-US`/`es` need
 * no region change), matching what `hreflang` and the `Intl` formatters
 * use — see src/i18n/locales.ts.
 */
export default async function LocaleLayout({
  children,
  params,
}: Readonly<{
  children: React.ReactNode;
  params: Promise<{ locale: string }>;
}>): Promise<React.ReactElement> {
  const locale = requireLocale((await params).locale);
  return (
    <html lang={localeToBcp47(locale)} className={fontVariableClasses} suppressHydrationWarning>
      <head>
        {/*
         * Plain synchronous <script src>, not `next/script`'s
         * `beforeInteractive` strategy: that strategy also injects its
         * own small inline bootstrap snippet
         * (`(self.__next_s=...).push(...)`) into the page, which would
         * need its own CSP admission alongside Next's unrelated
         * `__next_f` RSC-hydration inline scripts — a pre-existing,
         * separate problem this WP doesn't own. A plain tag keeps
         * theme-init.js's CSP story exactly "script-src 'self'", one
         * file, nothing inline. Synchronous is the point — it must run
         * and finish before body content paints — so
         * @next/next/no-sync-scripts is disabled right here, not
         * project-wide, with the reason spelled out.
         */}
        {/* eslint-disable-next-line @next/next/no-sync-scripts -- deliberately synchronous/blocking: the pre-paint theme script must finish before first paint, or the whole point (no flash) is lost. See the comment above. */}
        <script src="/theme-init.js" />
      </head>
      <body>{children}</body>
    </html>
  );
}

function requireLocale(value: string): Locale {
  if (!isSupportedLocale(value)) {
    notFound();
  }
  return value;
}
