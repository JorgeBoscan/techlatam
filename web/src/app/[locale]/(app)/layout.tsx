import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { AppShellProviders } from "@/components/app/shell/app-shell-providers";
import { JsonLd } from "@/components/seo/json-ld";
import { organizationJsonLd, webSiteJsonLd } from "@/components/seo/structured-data";
import { isSupportedLocale, type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

// Nested layouts under [locale] must each export generateStaticParams,
// or static export silently drops their routes (see
// [locale]/layout.tsx's comment, which WP07's (public)/layout.tsx also
// follows). No page exists under this group yet — WP13 onward add their
// own `(app)/<route>/page.tsx` — so this layout renders no route of its
// own until then; it still needs to be build-correct today because
// later WPs' pages are added underneath it, not reviewed alongside it.
export const dynamicParams = false;

export function generateStaticParams(): { locale: Locale }[] {
  return SUPPORTED_LOCALES.map((locale) => ({ locale }));
}

/**
 * Every signed-in route stays out of search (NFR-011, ARCHITECTURE
 * §12.1): set once here, on the group layout, so no later page under
 * `(app)/` can forget it — T062's validation checks this across the
 * built output, not per page. `sitemap.xml` (WP11) must also never list
 * a route from this group; confirmed by grep in this WP's handover note
 * (WP11 had not merged into this lane at the time of writing, so that
 * check could not be run against a real sitemap yet).
 */
export const metadata: Metadata = {
  robots: { index: false, follow: false },
};

/**
 * The signed-in route group's root (T060/T062). A server component (so
 * it can export the `metadata` above) that hands off to
 * `AppShellProviders`, a client component, for the query client,
 * session and the interactive shell itself.
 */
export default async function AppLayout({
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
    <>
      {/* T057: Organization and WebSite on every page, signed-in routes included — this is our own content, not job data, so F19's "no job text on public pages" guardrail doesn't apply to it. */}
      <JsonLd data={organizationJsonLd()} />
      <JsonLd data={webSiteJsonLd(`/${locale}`)} />
      <AppShellProviders locale={locale}>{children}</AppShellProviders>
    </>
  );
}
