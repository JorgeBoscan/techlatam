import type { ReactElement, ReactNode } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { CARD, H2 } from "../admin-card";
import { type Cell, changeParts, type ChangeUnit, isHidden } from "./usage-model";

/** Small pieces every tab shares (AdminUsage.dc.html): the card, the change chip, the "fewer than k" chip, the meter. */
const MUTED_P = "m-0 text-[13px] leading-[1.6] text-muted";
const CHIP_BASE = "inline-flex items-center rounded-full px-2.5 py-1 text-[12px] font-semibold whitespace-nowrap";

export const NOTE = MUTED_P;

/** AdminUsage `.tl-card`: the admin card with a 12 px column inside. `grow` is its flex rule; `warn` the warning look. */
export function UsageCard({
  grow,
  warn = false,
  testId,
  children,
}: {
  readonly grow: string;
  readonly warn?: boolean;
  readonly testId?: string;
  readonly children: ReactNode;
}): ReactElement {
  // A warning card swaps the surface and border for the danger ones: two background utilities on one element are won
  // by whichever the stylesheet lists last, not by the one written last.
  const look = warn
    ? `${CARD.replace(" border-border", "").replace(" bg-surface", "")} border-danger bg-danger-soft`
    : CARD;
  return (
    <div className={`${look} min-w-0 ${grow}`} {...(testId ? { "data-testid": testId } : {})}>
      <div className="flex min-w-0 flex-col gap-3">{children}</div>
    </div>
  );
}

/** A card's heading row: the 18 px title on the left, anything else (a legend, a line of text) on the right. */
export function CardHead({ title, aside }: { readonly title: string; readonly aside?: ReactNode }): ReactElement {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-2">
      <h2 className={H2}>{title}</h2>
      {aside}
    </div>
  );
}

/** The 12 px accent eyebrow of a figure card. */
export function Eyebrow({ children }: { readonly children: ReactNode }): ReactElement {
  return (
    <span className="text-[12px] leading-[15px] font-bold tracking-[0.08em] text-accent-text uppercase">
      {children}
    </span>
  );
}

/** The 28 px Space Grotesk figure; `danger` uses the danger ink (the sign-up burst, an error rate over its limit). */
export function Big({
  children,
  danger = false,
}: {
  readonly children: ReactNode;
  readonly danger?: boolean;
}): ReactElement {
  return (
    <span className={`font-display text-[28px] leading-[1.1] font-bold${danger ? " text-danger" : ""}`}>
      {children}
    </span>
  );
}

/** A section heading outside the cards ("Today", "Service"): 22 px, with its 13 px line under it. */
export function SectionTitle({ title, note }: { readonly title: string; readonly note: string }): ReactElement {
  return (
    <div className="flex flex-col gap-1">
      <h2 className="m-0 font-display text-[22px] leading-[1.2] font-bold tracking-[-0.01em] text-text">{title}</h2>
      <p className={MUTED_P}>{note}</p>
    </div>
  );
}

/** "▲12 %", "▼3 pts", or "—" when there is nothing to compare with. */
function changeText(locale: Locale, change: number | null | undefined, unit: ChangeUnit): string {
  const parts = changeParts(change, unit);
  if (parts === null) return "—";
  const key = unit === "pct" ? "usage.change.pct" : "usage.change.pts";
  return `${parts.arrow}${t(locale, "admin", key, { value: formatNumber(locale, parts.value) })}`;
}

/** The neutral change chip: "▲12 %", "▼3 pts", or "—" with nothing to compare. The danger ink is never used for a change. */
export function ChangeChip({
  locale,
  change,
  unit = "pct",
  title,
}: {
  readonly locale: Locale;
  readonly change: number | null | undefined;
  readonly unit?: ChangeUnit;
  /** What the change is against, when it is not the previous period. */
  readonly title?: string;
}): ReactElement {
  return (
    <span
      title={title ?? t(locale, "admin", "usage.change.title")}
      className={`${CHIP_BASE} gap-1.5 bg-chip text-text`}
    >
      {changeText(locale, change, unit)}
    </span>
  );
}

/**
 * The "fewer than [k]" chip (dashed `line` border, radius 6, lock icon). It is the one place a hidden figure is drawn,
 * on this page and on the Overview, and it carries only k, never a count.
 */
export function FewerThanK({ locale, k }: { readonly locale: Locale; readonly k: number }): ReactElement {
  const kText = formatNumber(locale, k);
  return (
    <span
      title={t(locale, "admin", "usage.hidden.title", { k: kText })}
      className="inline-flex items-center gap-1 rounded-md border border-dashed border-border px-1.5 py-0.5 text-[12px] font-normal whitespace-nowrap text-muted"
    >
      <svg
        aria-hidden="true"
        width="12"
        height="12"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <rect x="5" y="11" width="14" height="9" rx="2" />
        <path d="M8 11V8a4 4 0 0 1 8 0v3" />
      </svg>
      {t(locale, "admin", "usage.hidden.chip", { k: kText })}
    </span>
  );
}

/** A count of people in a table cell: the number, or the chip when it is hidden. */
export function CellValue({ locale, cell }: { readonly locale: Locale; readonly cell: Cell }): ReactElement {
  return isHidden(cell) ? <FewerThanK locale={locale} k={cell.lt} /> : <>{formatNumber(locale, cell)}</>;
}

/**
 * A big-number figure that may be hidden (Q10, answered (a) 2026-12-21): the number, or, when it is about fewer than k
 * people, the chip in the number's place (its change shows "—"). One place, so a different look is one change here.
 */
export function BigCell({
  locale,
  cell,
  danger = false,
}: {
  readonly locale: Locale;
  readonly cell: Cell;
  readonly danger?: boolean;
}): ReactElement {
  return isHidden(cell) ? (
    <FewerThanK locale={locale} k={cell.lt} />
  ) : (
    <Big danger={danger}>{formatNumber(locale, cell)}</Big>
  );
}

/**
 * The legend that explains the chip (Q10, answered (a) 2026-12-21): the same line under every section that shows a chip
 * (Today, Website vs AI app, the Overview's tiles) and at the bottom of Product; under a chart with a hidden day, the
 * one-line `days` form.
 */
export function HiddenLegend({
  locale,
  k,
  kind = "figure",
}: {
  readonly locale: Locale;
  readonly k: number;
  readonly kind?: "figure" | "days";
}): ReactElement {
  return (
    <p className={`${MUTED_P} flex flex-wrap items-center gap-2`}>
      <FewerThanK locale={locale} k={k} />
      <span>
        {t(locale, "admin", kind === "days" ? "usage.hidden.daysLegend" : "usage.hidden.legend", {
          k: formatNumber(locale, k),
        })}
      </span>
    </p>
  );
}

/** A meter (10 px, `panel` track, radius 999): `now` is 0 to 100. Danger ink above 80 % where the figure is a spend. */
export function Meter({
  label,
  now,
  danger = false,
}: {
  readonly label: string;
  readonly now: number;
  readonly danger?: boolean;
}): ReactElement {
  const value = Math.min(100, Math.max(0, now));
  return (
    <div
      role="meter"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(value)}
      className="h-2.5 overflow-hidden rounded-full bg-panel"
    >
      <div
        className={`h-2.5 rounded-full ${danger ? "bg-danger" : "bg-accent"}`}
        style={{ width: `${String(value)}%` }}
      />
    </div>
  );
}

/** The dashed box a chart shows when it has nothing: "No data yet. Figures start after the first daily summary." */
export function NoData({ locale, height }: { readonly locale: Locale; readonly height: number }): ReactElement {
  return (
    <div
      className="box-border flex items-center justify-center rounded-[10px] border border-dashed border-border p-3 text-center text-[13px] text-muted"
      style={{ height }}
    >
      {t(locale, "admin", "usage.noData")}
    </div>
  );
}
