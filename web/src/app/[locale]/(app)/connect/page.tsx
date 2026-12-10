import { TokensSection } from "@/components/app/tokens/tokens-section";
import { JsonLd } from "@/components/seo/json-ld";
import { webApplicationJsonLd } from "@/components/seo/structured-data";
import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale, type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

import { DocsNav } from "./docs-nav";
import { AgentSection, LimitsSection, QuickStartSection, SourceSection, ToolsSection } from "./docs-sections";

/**
 * "Connect your AI" (T087, FR-042). Built from
 * docs/design/pages/ConnectAI.dc.html, inside the signed-in route group,
 * whose layout already provides the shell, the `<main>` landmark and the
 * `noindex` metadata.
 *
 * Divergence from the design file, flagged per web/AGENTS.md ("if the
 * design and the PRD disagree, follow the PRD and flag it"): the design's
 * tools table lists ten tools and two prompts, which is F8's eventual set.
 * The v0 MCP contract has five tools (maintainer, 2026-12-05), and documenting
 * a tool an MCP client author cannot call would be a false promise, so only
 * those five appear (`docs-sections.tsx`). Recorded in
 * docs/design/checklists/ConnectAI.md, allowed difference A2 (WP15 copies it
 * into docs/DECISIONS.md).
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
    <div className="mx-auto w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      {/* WebApplication's other natural home (T057 step 1): this is where a visitor connects techlatam as a tool. */}
      <JsonLd data={webApplicationJsonLd(`/${locale}/connect`)} />
      <div className="flex flex-wrap items-start gap-8">
        <DocsNav locale={locale} />
        <article className="flex min-w-0 flex-[999_1_560px] flex-col gap-6">
          <div className="flex flex-col gap-2">
            <h1 className="m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] min-[641px]:text-[34px]">
              {t(locale, "connect", "title")}
            </h1>
            <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "connect", "intro")}</p>
          </div>
          <QuickStartSection locale={locale} />
          <TokensSection locale={locale} />
          <ToolsSection locale={locale} />
          <SourceSection locale={locale} />
          <LimitsSection locale={locale} />
          <AgentSection locale={locale} />
        </article>
      </div>
    </div>
  );
}
