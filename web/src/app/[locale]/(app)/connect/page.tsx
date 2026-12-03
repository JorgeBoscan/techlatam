import { TokensSection } from "@/components/app/tokens/tokens-section";
import { JsonLd } from "@/components/seo/json-ld";
import { webApplicationJsonLd } from "@/components/seo/structured-data";
import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale, type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

import { LimitsSection, QuickStartSection, SourceSection, ToolsSection } from "./docs-sections";

/**
 * "Connect your AI" (T087, FR-042). Built from
 * docs/design/pages/ConnectAI.dc.html, inside the signed-in route group,
 * whose layout already provides the shell, the `<main>` landmark and the
 * `noindex` metadata.
 *
 * Divergence from the design file, flagged per web/AGENTS.md ("if the
 * design and the PRD disagree, follow the PRD and flag it"): the design's
 * tools table lists eleven tools and prompts, which is F8's eventual set.
 * PRD §12.1's v0 set is four, and documenting a tool an MCP client author
 * cannot call would be a false promise, so only those four appear
 * (`docs-sections.tsx`). Recorded in docs/DECISIONS.md.
 *
 * Nested layouts and pages under `[locale]` must each export
 * `generateStaticParams`, or the static export silently drops their
 * routes (see `(app)/layout.tsx`).
 */
export const dynamicParams = false;

export function generateStaticParams(): { locale: Locale }[] {
  return SUPPORTED_LOCALES.map((locale) => ({ locale }));
}

export default async function ConnectPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-10 px-4 py-8 sm:px-6">
      {/* WebApplication's other natural home (T057 step 1): this is where a visitor connects TechLatam as a tool. */}
      <JsonLd data={webApplicationJsonLd(`/${locale}/connect`)} />
      <header className="flex flex-col gap-3">
        <h1 className="font-display text-3xl font-bold text-text">{t(locale, "connect", "title")}</h1>
        <p className="text-muted">{t(locale, "connect", "intro")}</p>
      </header>
      <QuickStartSection locale={locale} />
      <TokensSection locale={locale} />
      <ToolsSection locale={locale} />
      <SourceSection locale={locale} />
      <LimitsSection locale={locale} />
    </div>
  );
}
