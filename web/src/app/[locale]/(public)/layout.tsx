import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PublicFooter } from "@/components/public/footer";
import { PublicHeader } from "@/components/public/header";
import { JsonLd } from "@/components/seo/json-ld";
import { organizationJsonLd, webSiteJsonLd } from "@/components/seo/structured-data";
import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale, isSupportedLocale, type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

// Nested layouts under [locale] must each export generateStaticParams,
// or static export silently drops their routes (T016's comment on
// src/app/[locale]/layout.tsx).
export const dynamicParams = false;

export function generateStaticParams(): { locale: Locale }[] {
  return SUPPORTED_LOCALES.map((locale) => ({ locale }));
}

/**
 * T056: the ONE place `openGraph`/`twitter` are set for every public
 * page — deliberately here, not in `lib/seo/metadata.ts`'s per-page
 * helper (see that file's header comment for why setting them per page
 * would silently drop the `og:image` Next's `opengraph-image.tsx` file
 * convention injects at exactly this layer). Every public page
 * therefore shares one generic Open Graph title/description (plus its
 * own locale's generated image) rather than a bespoke one per page —
 * the same "one per page type" trade-off T056 step 4 names for the
 * image, extended to the card's text for the same mechanical reason.
 * The real per-page signal search engines use, `<title>`/
 * `<meta name="description">`, stays distinct per page either way
 * (`pageMetadata` sets those, unaffected by this).
 */
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  const title = t(locale, "landing", "meta.title");
  const description = t(locale, "landing", "meta.description");
  return { openGraph: { title, description }, twitter: { card: "summary_large_image", title, description } };
}

/**
 * The public route group's shell (T032/T033): header, main content, footer.
 * A flex column on this wrapper — not `100vh` — is what keeps the footer
 * at the bottom of a short page without adding a scrollbar on a tall one;
 * a mobile browser's toolbar changes the viewport height, which breaks a
 * `100vh`-based approach (T033 edge case).
 *
 * This is also the import boundary's real directory (plan.md's Structure
 * Decision, C-004): everything under `(public)/` and `components/public/`
 * is forbidden by eslint.config.mjs from importing `@/lib/queries/*`, so
 * a public page structurally cannot reach job data. See
 * web/e2e/specs/public-shell.spec.ts (T036) for the fixture that proves
 * the rule's path patterns actually match these directories.
 */
export default async function PublicLayout({
  children,
  params,
}: Readonly<{
  children: React.ReactNode;
  params: Promise<{ locale: string }>;
}>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  if (!isSupportedLocale(rawLocale)) {
    notFound();
  }
  const locale: Locale = rawLocale;

  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      {/* T057: Organization and WebSite on every public page, emitted once here rather than per route.tsx. */}
      <JsonLd data={organizationJsonLd()} />
      <JsonLd data={webSiteJsonLd(`/${locale}`)} />
      <PublicHeader locale={locale} />
      <main id="main-content" className="flex-1">
        {children}
      </main>
      <PublicFooter locale={locale} />
    </div>
  );
}
