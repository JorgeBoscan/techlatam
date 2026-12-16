import { MCP_SERVER_URL } from "@/components/app/tokens/mcp-config";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { reveal } from "./reveal";
import { H2_CLASS } from "./section-heading";

/**
 * The "Connect your AI" band (Main.dc.html `#ai`): a dark `inverse` section with a 22 px grid of 1.2 px
 * `inverse-border` dots, copy and a button on the left, a chat card on the right.
 *
 * The chat card's two jobs are illustrative (FR-012, maintainer decision 2026-12-04): a role family
 * ("Backend role"), the design's own "Company A" and "Company H" and made-up scores name no real job,
 * company or score. The source platform name is allowed; the mono source line is the design's.
 */
export function LandingConnectAi({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section
      id="ai"
      className="scroll-mt-[84px] bg-inverse text-inverse-text [background-image:radial-gradient(var(--color-inverse-border)_1.2px,transparent_1.3px)] [background-size:22px_22px]"
    >
      <div className="mx-auto box-content flex max-w-[1200px] flex-wrap items-center gap-12 px-6 py-14 min-[821px]:py-[88px]">
        <div {...reveal("right", 0)} className="flex min-w-0 flex-[1_1_420px] flex-col gap-[18px]">
          <span className="text-[13px] leading-[normal] font-bold tracking-[0.08em] text-accent-on-inverse uppercase">
            {t(locale, "landing", "connectAi.eyebrow")}
          </span>
          <h2 className={H2_CLASS}>{t(locale, "landing", "connectAi.heading")}</h2>
          <p className="text-[17px] leading-[1.6] text-inverse-muted">{t(locale, "landing", "connectAi.body")}</p>
          <div>
            <a
              href={`/${locale}/connect`}
              className="box-border inline-flex min-h-12 items-center rounded-[12px] bg-accent px-5 py-3.5 leading-[normal] font-semibold text-on-accent"
            >
              {t(locale, "landing", "connectAi.cta")}
            </a>
          </div>
        </div>
        <ChatCard locale={locale} />
      </div>
    </section>
  );
}

function ChatCard({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div
      {...reveal("up", 150)}
      className="box-content flex min-w-0 flex-[1_1_460px] flex-col gap-3.5 rounded-[18px] border border-inverse-border bg-inverse-panel p-[22px] text-sm leading-[1.55]"
    >
      <div className="max-w-[80%] self-end rounded-[12px] bg-inverse-border px-3.5 py-2.5">
        {t(locale, "landing", "connectAi.demoPrompt")}
      </div>
      <div className="flex max-w-[92%] flex-col gap-2">
        <span>{t(locale, "landing", "connectAi.demoLead")}</span>
        <span>
          <strong>{t(locale, "landing", "connectAi.demoJob1Title")}</strong>
          {t(locale, "landing", "connectAi.demoJob1Detail")}
        </span>
        <span>
          <strong>{t(locale, "landing", "connectAi.demoJob2Title")}</strong>
          {t(locale, "landing", "connectAi.demoJob2Detail")}
        </span>
        <span className="font-mono text-xs text-inverse-muted">{t(locale, "landing", "connectAi.demoSource")}</span>
      </div>
      <div className="border-t border-inverse-border pt-3 font-mono text-xs [overflow-wrap:anywhere] text-inverse-muted">
        {t(locale, "landing", "connectAi.demoCommand", { mcpUrl: MCP_SERVER_URL })}
      </div>
    </div>
  );
}
