import type { ReactElement } from "react";

import { CopyBlock } from "@/components/app/tokens/copy-block";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The prose half of the Connect page (T087): quick start, tools, the
 * source object, and limits. Split out of `page.tsx` so each piece stays
 * inside the area's size limits, and kept as server components — none of
 * it is interactive except the copy button, which is a client component
 * of its own.
 */

/** The four tools PRD §12.1 lists for v0 — and only those. */
const V0_TOOLS = [
  { key: "setProfile", kind: "write" },
  { key: "listNewJobs", kind: "read" },
  { key: "getJob", kind: "read" },
  { key: "updateJobStatus", kind: "write" },
] as const;

/**
 * An example of the `source` object every job carries (ARCHITECTURE
 * §11). Serialised from data, so the snippet cannot be malformed.
 */
const SOURCE_EXAMPLE = {
  source: {
    name: "Greenhouse",
    type: "ats",
    url: "https://boards.example.com/company-a/jobs/123",
    attribution: "Posted on Company A's job board",
    retrieved_at: "2026-11-30T09:12:00Z",
  },
};

export function QuickStartSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section id="quick-start" className="flex flex-col gap-3">
      <h2 className="font-display text-2xl font-bold text-text">{t(locale, "connect", "quickStart.heading")}</h2>
      <ol className="flex list-decimal flex-col gap-2 pl-5 text-text">
        <li>{t(locale, "connect", "quickStart.step1")}</li>
        <li>{t(locale, "connect", "quickStart.step2")}</li>
        <li>{t(locale, "connect", "quickStart.step3")}</li>
      </ol>
    </section>
  );
}

export function ToolsSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section id="tools" className="flex flex-col gap-3">
      <h2 className="font-display text-2xl font-bold text-text">{t(locale, "connect", "tools.heading")}</h2>
      <p className="text-muted">{t(locale, "connect", "tools.intro")}</p>
      <ul className="flex flex-col gap-3">
        {V0_TOOLS.map((tool) => (
          <li
            key={tool.key}
            className="flex flex-col gap-1 rounded-[14px] border border-border bg-surface p-4 sm:flex-row sm:items-baseline sm:gap-4"
          >
            <span className="inline-flex w-fit shrink-0 rounded-full bg-accent-soft px-2.5 py-1 text-xs font-semibold text-accent-text">
              {t(locale, "connect", tool.kind === "read" ? "tools.read" : "tools.write")}
            </span>
            <code className="font-mono text-sm font-medium text-text">
              {t(locale, "connect", `tools.${tool.key}.name`)}
            </code>
            <span className="text-sm text-muted">{t(locale, "connect", `tools.${tool.key}.what`)}</span>
          </li>
        ))}
      </ul>
      <p className="text-sm text-muted">{t(locale, "connect", "tools.later")}</p>
    </section>
  );
}

export function SourceSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section id="source" className="flex flex-col gap-3">
      <h2 className="font-display text-2xl font-bold text-text">{t(locale, "connect", "source.heading")}</h2>
      <p className="text-muted">{t(locale, "connect", "source.body")}</p>
      <p className="text-sm text-muted">{t(locale, "connect", "source.snippetCaption")}</p>
      <CopyBlock locale={locale} code={JSON.stringify(SOURCE_EXAMPLE, null, 2)} testId="source-example" />
    </section>
  );
}

export function LimitsSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section id="limits" className="flex flex-col gap-3">
      <h2 className="font-display text-2xl font-bold text-text">{t(locale, "connect", "limits.heading")}</h2>
      {/* No rate-limit number appears in this copy. The figures are
          service configuration (ARCHITECTURE §16) and would go stale the
          first time they are tuned, so the page states that limits exist
          and what happens when one is hit. */}
      <p className="text-muted">{t(locale, "connect", "limits.body")}</p>
      {/* C-010 / ARCHITECTURE §16, stated plainly to the audience most
          likely to test it. */}
      <p data-testid="limits-no-admin" className="rounded-[10px] border border-border bg-panel p-4 text-text">
        {t(locale, "connect", "limits.noAdmin")}
      </p>
      <p className="text-muted">{t(locale, "connect", "limits.revoke")}</p>
    </section>
  );
}
