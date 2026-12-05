import type { ReactElement, ReactNode } from "react";

import { CodeBlock } from "@/components/app/tokens/code-block";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The prose half of the Connect page (T087, ConnectAI.dc.html): quick start, tools, the source object, and limits.
 * Server components: none of it is interactive.
 */

/** The five tools the v0 MCP contract lists (maintainer, 2026-12-05) — and only those, in the design's order. */
const V0_TOOLS = [
  { key: "setProfile", kind: "write" },
  { key: "getProfile", kind: "read" },
  { key: "listNewJobs", kind: "read" },
  { key: "getJob", kind: "read" },
  { key: "updateJobStatus", kind: "write" },
] as const;

/**
 * The shape of the `source` object every job carries (ARCHITECTURE §11), as ConnectAI.dc.html shows it: a fragment
 * with placeholder values, not a real job.
 */
const SOURCE_EXAMPLE = [
  '"source": { "name": "Greenhouse", "type": "ats", "url": "https://…",',
  '            "attribution": "Posted on Company A\'s job board", "retrieved_at": "…" }',
].join("\n");

const CELL = "border-b border-border px-3 py-2.5";

/** A section: `scroll-mt-[84px]` keeps its heading clear of the sticky header after an anchor jump (`[id]` in the design). */
function Section({
  id,
  gap,
  heading,
  children,
}: {
  readonly id: string;
  readonly gap: "gap-2" | "gap-2.5" | "gap-3";
  readonly heading: string;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <section id={id} className={`flex scroll-mt-[84px] flex-col ${gap}`}>
      <h2 className="m-0 font-display text-xl leading-[1.2] font-bold tracking-[-0.01em]">{heading}</h2>
      {children}
    </section>
  );
}

export function QuickStartSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Section id="quick" gap="gap-3" heading={t(locale, "connect", "quickStart.heading")}>
      <ol className="m-0 list-decimal pl-5 text-[15px] leading-[1.7]">
        <li>{t(locale, "connect", "quickStart.step1")}</li>
        <li>{t(locale, "connect", "quickStart.step2")}</li>
        <li>{t(locale, "connect", "quickStart.step3")}</li>
      </ol>
    </Section>
  );
}

export function ToolsSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Section id="tools" gap="gap-2.5" heading={t(locale, "connect", "tools.heading")}>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse">
          {/* The design draws no header row; the screen reader still gets one (a data table needs column headers). */}
          <thead className="sr-only">
            <tr>
              <th>{t(locale, "connect", "tools.colKind")}</th>
              <th>{t(locale, "connect", "tools.colName")}</th>
              <th>{t(locale, "connect", "tools.colWhat")}</th>
            </tr>
          </thead>
          <tbody>
            {V0_TOOLS.map((tool) => (
              <tr key={tool.key}>
                <td className={CELL}>
                  <span className="rounded-sm border border-border bg-panel px-1.5 py-0.5 text-[11px] font-bold uppercase">
                    {t(locale, "connect", tool.kind === "read" ? "tools.read" : "tools.write")}
                  </span>
                </td>
                <td className={`${CELL} font-mono text-[13px]`}>{t(locale, "connect", `tools.${tool.key}.name`)}</td>
                <td className={`${CELL} text-[14px] text-muted`}>{t(locale, "connect", `tools.${tool.key}.what`)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="m-0 text-[13px] leading-[1.6] text-muted">{t(locale, "connect", "tools.later")}</p>
    </Section>
  );
}

export function SourceSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Section id="source" gap="gap-2.5" heading={t(locale, "connect", "source.heading")}>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "source.body")}</p>
      <CodeBlock code={SOURCE_EXAMPLE} testId="source-example" />
    </Section>
  );
}

export function LimitsSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Section id="limits" gap="gap-2" heading={t(locale, "connect", "limits.heading")}>
      {/* No rate-limit number appears in this copy. The figures are
          service configuration (ARCHITECTURE §16) and would go stale the
          first time they are tuned, so the page states that limits exist
          and what happens when one is hit. */}
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "limits.body")}</p>
      {/* C-010 / ARCHITECTURE §16, stated plainly to the audience most
          likely to test it. */}
      <p
        data-testid="limits-no-admin"
        className="m-0 rounded-[10px] border border-border bg-panel p-4 text-sm leading-[1.6] text-text"
      >
        {t(locale, "connect", "limits.noAdmin")}
      </p>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "limits.revoke")}</p>
    </Section>
  );
}
