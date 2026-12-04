import { MCP_SERVER_URL } from "@/components/app/tokens/mcp-config";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The "Connect your AI" marketing section (T035). Matches
 * docs/design/pages/Main.dc.html's `#ai` section, except the chat mockup's
 * reply never names a job: the design's version names two fictitious jobs
 * by title and company, which C-004 forbids on a public page regardless
 * of being fictional — see landing-hero.tsx's file comment for the fuller
 * explanation of this divergence, recorded in this WP's handover note.
 */
export function LandingConnectAi({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section id="ai" className="scroll-mt-20 bg-inverse text-inverse-text">
      <div className="mx-auto flex max-w-[1200px] flex-wrap items-center gap-12 px-5 py-14 sm:px-6 min-[820px]:py-[88px]">
        <div className="flex min-w-[320px] flex-1 flex-col gap-4.5">
          <span className="text-[13px] font-bold uppercase tracking-[0.08em] text-accent-on-inverse">
            {t(locale, "landing", "connectAi.eyebrow")}
          </span>
          <h2 className="font-display text-[clamp(30px,6.5vw,42px)] leading-[1.1] font-bold tracking-tight">
            {t(locale, "landing", "connectAi.heading")}
          </h2>
          <p className="text-[17px] leading-relaxed text-inverse-muted">{t(locale, "landing", "connectAi.body")}</p>
          <div>
            <a
              href={`/${locale}/connect-ai`}
              className="inline-flex min-h-12 items-center rounded-[12px] bg-accent px-5 py-3.5 font-semibold text-on-accent"
            >
              {t(locale, "landing", "connectAi.cta")}
            </a>
          </div>
        </div>
        <div className="min-w-0 flex-1 basis-[460px] rounded-[18px] border border-inverse-border bg-inverse-panel p-5.5">
          <div className="flex flex-col gap-3.5 text-sm leading-relaxed">
            <p className="w-fit max-w-[80%] self-end rounded-[12px] bg-inverse-border px-3.5 py-2.5">
              {t(locale, "landing", "connectAi.demoPrompt")}
            </p>
            <p className="max-w-[92%]">{t(locale, "landing", "connectAi.demoReply")}</p>
            <p className="border-t border-inverse-border pt-3 font-mono text-xs text-inverse-muted">
              {t(locale, "landing", "connectAi.demoCommand", { mcpUrl: MCP_SERVER_URL })}
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
