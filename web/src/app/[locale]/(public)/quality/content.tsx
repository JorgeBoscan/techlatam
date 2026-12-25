import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import type { QualityView } from "@/lib/quality/quality-source";

import { CARD_CLASS, PageMain, PageTitleBlock } from "../content-page";
import { AiCard } from "./ai-card";
import { QualityCard } from "./quality-card";

// The README's "Quality numbers" section, on the public code mirror the footer already links.
const METHOD_URL = "https://github.com/JorgeBoscan/techlatam#quality-numbers";

const MAKE_EVAL = "make eval";

/** The footnote with `make eval` in a code element: the translated sentence is split at its `{command}` slot. */
function Measured({ locale, version }: { readonly locale: Locale; readonly version: string }): React.ReactElement {
  const [before = "", after = ""] = t(locale, "quality", "measured", { version, command: "\u0000" }).split("\u0000");
  return (
    <p className="m-0 text-[14px] leading-[1.6] text-muted">
      {before}
      <code className="rounded-[6px] bg-chip px-1.5 py-0.5 font-mono text-[13px] text-text">{MAKE_EVAL}</code>
      {after}
    </p>
  );
}

/**
 * The Quality page (v1-35): the committed quality numbers of every release, from `evals/*.json` read at build time.
 * Aggregates only, no client fetch: every number is in the HTML. No render of this page exists; it is built from the
 * Coverage and Sources pages' card, heading and row styles (docs/design/checklists/Quality.md).
 */
export function QualityPageContent({
  locale,
  data,
}: {
  readonly locale: Locale;
  readonly data: QualityView;
}): React.ReactElement {
  return (
    <PageMain>
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) },
          { label: t(locale, "quality", "breadcrumb") },
        ]}
      />
      <PageTitleBlock heading={t(locale, "quality", "heading")} intro={t(locale, "quality", "intro")} />
      <p className={`${CARD_CLASS} m-0 text-[15px] leading-[1.6] text-text`}>{t(locale, "quality", "note")}</p>
      <QualityCard locale={locale} group="parser" rows={data.parser} releases={data.releases} />
      <QualityCard locale={locale} group="eligibility" rows={data.eligibility} releases={data.releases} />
      <QualityCard locale={locale} group="ranking" rows={data.ranking} releases={data.releases} />
      <AiCard locale={locale} ai={data.ai} />
      <section className="flex flex-col gap-3">
        <Measured locale={locale} version={data.current} />
        <h2 className="m-0 font-display text-[18px] leading-[1.2] font-bold text-text">
          {t(locale, "quality", "releases.heading")}
        </h2>
        <ul aria-label={t(locale, "quality", "releases.label")} className="m-0 flex list-none flex-wrap gap-2 p-0">
          {data.releases.map((version) => (
            <li key={version} className="rounded-[8px] bg-chip px-2.5 py-1 text-[13px] text-muted">
              {version}
            </li>
          ))}
        </ul>
        <a
          href={METHOD_URL}
          className="inline-flex min-h-11 items-center self-start text-[14px] text-accent-text underline"
        >
          {t(locale, "quality", "method")}
        </a>
      </section>
    </PageMain>
  );
}
