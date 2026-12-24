import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

/** One row of a breakdown: its label, its count and its share of the card's total (0-100, the bar's width). */
export interface BreakdownRow {
  /** Stable identity of the row (the work mode), so a new answer updates it in place. */
  readonly key: string;
  readonly label: string;
  readonly count: number;
  readonly share: number;
}

/**
 * A labelled breakdown ("By work mode", "By role family"): per row a 160 px label, a 14 px `accent`-on-`panel` bar sized
 * by the row's share of the total, and a 60 px right-aligned count (Country.dc.html). Renders `empty` instead of a blank
 * card when `rows` has nothing (T045: sparse data must look complete, not broken).
 */
export function BreakdownCard({
  locale,
  heading,
  rows,
  empty,
}: {
  readonly locale: Locale;
  readonly heading: string;
  readonly rows: readonly BreakdownRow[];
  readonly empty: string;
}): React.ReactElement {
  return (
    <div className="box-border flex flex-[1_1_460px] flex-col gap-3 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6">
      <h2 className="m-0 font-display text-[18px] leading-[1.2] font-bold tracking-[-0.01em] text-text">{heading}</h2>
      {rows.length === 0 ? (
        <p className="m-0 text-[14px] text-muted">{empty}</p>
      ) : (
        rows.map((row) => (
          <div key={row.key} className="flex items-center gap-3 text-[14px]">
            <span className="flex-[0_0_160px]">{row.label}</span>
            <div aria-hidden="true" className="h-3.5 flex-auto rounded-[4px] bg-panel">
              <div className="h-3.5 rounded-[4px] bg-accent" style={{ width: `${String(row.share)}%` }} />
            </div>
            <span className="flex-[0_0_60px] text-right text-muted">{formatNumber(locale, row.count)}</span>
          </div>
        ))
      )}
    </div>
  );
}
