import "./ai-card.css";

import { t, tOptional } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { AiComparison, AiRow } from "@/lib/quality/quality-source";

import { CARD_CLASS, CARD_HEADING_CLASS } from "../content-page";
import { ChangeCell, changeFromDelta, percent } from "./quality-card";

// The Quality card's rows, with the columns name · rules · AI · difference; the layout is in ai-card.css.
function Figure({
  locale,
  label,
  value,
}: {
  readonly locale: Locale;
  readonly label: string;
  readonly value: number | null;
}): React.ReactElement {
  // One text node per string: React puts a comment marker between adjacent ones, and each marker is bytes in the HTML.
  return (
    <span>
      <span>{`${label}: `}</span>
      {value === null ? "—" : percent(locale, value)}
    </span>
  );
}

function AiRowItem({ locale, row }: { readonly locale: Locale; readonly row: AiRow }): React.ReactElement {
  const name = tOptional(locale, "quality", row.labelKey) ?? row.key;
  const metric = t(locale, "quality", `metrics.${row.metric}`);
  return (
    <li className="ai-row ai-grid">
      <span>
        {`${name} `}
        <span className="text-muted">{`· ${metric}`}</span>
      </span>
      <Figure locale={locale} label={t(locale, "quality", "ai.columns.rules")} value={row.rules} />
      <Figure locale={locale} label={t(locale, "quality", "ai.columns.ai")} value={row.ai} />
      <span>
        <span className="sr-only">{`${t(locale, "quality", "ai.columns.difference")}: `}</span>
        <ChangeCell locale={locale} change={changeFromDelta(row.delta, false)} />
      </span>
    </li>
  );
}

function Footer({ locale, ai }: { readonly locale: Locale; readonly ai: AiComparison }): React.ReactElement {
  const cost = formatNumber(locale, ai.usdPerRanking, { minimumFractionDigits: 4, maximumFractionDigits: 4 });
  const date = formatDate(locale, new Date(`${ai.recorded}T00:00:00Z`), { dateStyle: "medium", timeZone: "UTC" });
  const key = ai.costSource === "test_set" ? "ai.footerTestSet" : "ai.footer";
  return (
    <>
      <p className="m-0 mt-2 text-[14px] leading-[1.6] text-text">
        {t(locale, "quality", key, { cost, model: ai.modelDisplay, date })}
      </p>
      {ai.rulesPoolCurrent ? null : (
        <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "quality", "ai.earlier")}</p>
      )}
    </>
  );
}

/** The AI re-ranking against the rules, per persona: both figures and the difference, the cost and the recording's date. */
export function AiCard({
  locale,
  ai,
}: {
  readonly locale: Locale;
  readonly ai: AiComparison | null;
}): React.ReactElement {
  return (
    <section className={`${CARD_CLASS} gap-1.5`}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "quality", "ai.heading")}</h2>
      {ai === null ? (
        <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "quality", "ai.empty")}</p>
      ) : (
        <>
          <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "quality", "ai.note")}</p>
          <div
            aria-hidden="true"
            className="ai-grid mt-2 hidden border-b border-border pb-2 text-[13px] text-muted min-[641px]:grid"
          >
            <span>{t(locale, "quality", "columns.name")}</span>
            <span>{t(locale, "quality", "ai.columns.rules")}</span>
            <span>{t(locale, "quality", "ai.columns.ai")}</span>
            <span>{t(locale, "quality", "ai.columns.difference")}</span>
          </div>
          <ul className="m-0 list-none p-0">
            {ai.rows.map((row) => (
              <AiRowItem key={`${row.labelKey}:${row.metric}`} locale={locale} row={row} />
            ))}
          </ul>
          <Footer locale={locale} ai={ai} />
        </>
      )}
    </section>
  );
}
