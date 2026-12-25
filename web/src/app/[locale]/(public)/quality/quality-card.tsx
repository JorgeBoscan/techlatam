import { t, tOptional } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { QualityRow } from "@/lib/quality/quality-source";

import { CARD_CLASS, CARD_HEADING_CLASS } from "../content-page";
import { Sparkline } from "./sparkline";

// Phone (≤ 640 px): name and current value on one line, change and history on the next. From 641 px one line, four columns.
const GRID_COLUMNS = "grid-cols-[minmax(0,1fr)_auto] min-[641px]:grid-cols-[minmax(0,1fr)_72px_210px_96px]";
const ROW_GRID = `grid ${GRID_COLUMNS} items-center gap-x-3 gap-y-1 min-[641px]:gap-x-4`;
// The same classes, written once on the list instead of on each of its ~30 rows (the page's HTML is mostly those
// repeated class strings otherwise). Written out in full: Tailwind finds a class only as a whole string in the source.
const LIST_ROWS =
  "[&>li]:grid [&>li]:grid-cols-[minmax(0,1fr)_auto] min-[641px]:[&>li]:grid-cols-[minmax(0,1fr)_72px_210px_96px] [&>li]:items-center [&>li]:gap-x-3 [&>li]:gap-y-1 min-[641px]:[&>li]:gap-x-4 [&>li]:min-h-11 [&>li]:border-b [&>li]:border-border [&>li]:py-2 [&>li]:text-[14px]";

const PERCENT_ONE_DECIMAL = { style: "percent", minimumFractionDigits: 1, maximumFractionDigits: 1 } as const;

export const percent = (locale: Locale, value: number): string => formatNumber(locale, value, PERCENT_ONE_DECIMAL);

export type Change =
  { readonly kind: "none" } | { readonly kind: "same" } | { readonly kind: "better" | "worse"; readonly delta: number };

/** A signed difference as a change; `higherIsWorse` flips which direction is better. */
export function changeFromDelta(delta: number | null, higherIsWorse: boolean): Change {
  if (delta === null) return { kind: "none" };
  if (Math.abs(delta) < 1e-9) return { kind: "same" };
  return { kind: delta > 0 !== higherIsWorse ? "better" : "worse", delta };
}

function changeOf(row: QualityRow): Change {
  const delta = row.current === null || row.previous === null ? null : row.current - row.previous;
  return changeFromDelta(delta, row.higherIsWorse);
}

/** The version and value at the first release and at every release where the value moved (a flat run is not repeated). */
function historyPoints(locale: Locale, row: QualityRow, releases: readonly string[]): string {
  const points: string[] = [];
  let last: number | null = null;
  for (const [i, value] of row.history.entries()) {
    if (value !== null && value !== last) points.push(`${releases.at(i) ?? ""}: ${percent(locale, value)}`);
    last = value ?? last;
  }
  return points.join(", ");
}

const ARROW_UP = "M5 1 L9 7 L1 7 Z";
const ARROW_DOWN = "M5 9 L9 3 L1 3 Z";

/** The change as an arrow, a signed value in points and a word; the color only repeats it. */
export function ChangeCell({
  locale,
  change,
}: {
  readonly locale: Locale;
  readonly change: Change;
}): React.ReactElement {
  if (change.kind === "none") {
    return (
      <span className="text-muted">
        <span aria-hidden="true">—</span>
        <span className="sr-only">{t(locale, "quality", "change.none")}</span>
      </span>
    );
  }
  if (change.kind === "same") {
    return <span className="text-muted">{t(locale, "quality", "change.same")}</span>;
  }
  const points = formatNumber(locale, change.delta * 100, {
    signDisplay: "exceptZero",
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  });
  // The direction is an arrow and a word, never the color alone (the color only repeats it).
  return (
    <span
      className={`inline-flex items-center gap-1.5 ${change.kind === "better" ? "text-accent-text" : "text-danger"}`}
    >
      <svg aria-hidden="true" viewBox="0 0 10 10" width="10" height="10" fill="currentColor">
        <path d={change.delta > 0 ? ARROW_UP : ARROW_DOWN} />
      </svg>
      <span>{t(locale, "quality", "change.points", { value: points })}</span>
      <span className="font-semibold">{t(locale, "quality", `change.${change.kind}`)}</span>
    </span>
  );
}

function Row({
  locale,
  row,
  releases,
}: {
  readonly locale: Locale;
  readonly row: QualityRow;
  readonly releases: readonly string[];
}): React.ReactElement {
  // A key with no label falls back to the raw key (a unit test keeps every key of the newest release labelled).
  const name = tOptional(locale, "quality", row.labelKey) ?? row.key;
  const metric = t(locale, "quality", `metrics.${row.metric}`);
  const alt = t(locale, "quality", "history.label", {
    name,
    metric,
    points: historyPoints(locale, row, releases),
    version: releases.at(-1) ?? "",
  });
  return (
    <li>
      <span>
        {name} <span className="text-muted">· {metric}</span>
      </span>
      <span className="text-right font-semibold min-[641px]:text-left">
        <span className="sr-only">{t(locale, "quality", "columns.current")}: </span>
        {row.current === null ? "—" : percent(locale, row.current)}
      </span>
      <span>
        <span className="sr-only">{t(locale, "quality", "columns.change")}: </span>
        <ChangeCell locale={locale} change={changeOf(row)} />
      </span>
      <span className="flex justify-end min-[641px]:justify-start">
        <Sparkline values={row.history} label={alt} />
      </span>
    </li>
  );
}

/** One group of metrics as a card: a heading, a note, a header row (from 641 px; the phone has stacked rows) and a row per metric. */
export function QualityCard({
  locale,
  group,
  rows,
  releases,
}: {
  readonly locale: Locale;
  readonly group: "parser" | "eligibility" | "ranking";
  readonly rows: readonly QualityRow[];
  readonly releases: readonly string[];
}): React.ReactElement {
  return (
    <section className={`${CARD_CLASS} gap-1.5`}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "quality", `groups.${group}.heading`)}</h2>
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "quality", `groups.${group}.note`)}</p>
      <div
        aria-hidden="true"
        className={`${ROW_GRID} mt-2 hidden border-b border-border pb-2 text-[13px] text-muted min-[641px]:grid`}
      >
        <span>{t(locale, "quality", "columns.name")}</span>
        <span>{t(locale, "quality", "columns.current")}</span>
        <span>{t(locale, "quality", "columns.change")}</span>
        <span>{t(locale, "quality", "columns.history")}</span>
      </div>
      <ul className={`m-0 list-none p-0 ${LIST_ROWS}`}>
        {rows.map((row) => (
          <Row key={`${row.labelKey}:${row.metric}`} locale={locale} row={row} releases={releases} />
        ))}
      </ul>
    </section>
  );
}
