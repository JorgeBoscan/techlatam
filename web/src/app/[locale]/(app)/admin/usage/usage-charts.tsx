import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { dayLabel } from "./usage-format";
import { barHeights, hasValues, type Point } from "./usage-model";
import { HiddenLegend, NoData } from "./usage-parts";

/** The bar charts (AdminUsage.dc.html): bars from the real data, an axis, and a text version for screen readers. */
type Format = (value: number) => string;

/** The gap between bars: 10, 4 or 1 px for 7, 30 or 90 days. */
function gapClass(days: number): string {
  if (days <= 7) return "gap-2.5";
  return days <= 30 ? "gap-1" : "gap-px";
}

function pointText(locale: Locale, point: Point, format: Format): string {
  if (point.lt !== undefined) return t(locale, "admin", "usage.hidden.chip", { k: formatNumber(locale, point.lt) });
  return point.value === null ? t(locale, "admin", "usage.chart.none") : format(point.value);
}

/**
 * The hidden table behind a chart: dates and values (a hidden day reads "fewer than k", never a number), so the chart is
 * not only a picture. It sits beside the `role="img"` block, because an image's children are not read.
 */
function ChartTable({
  locale,
  label,
  rows,
  headers,
}: {
  readonly locale: Locale;
  readonly label: string;
  readonly headers: readonly string[];
  readonly rows: readonly { readonly date: string; readonly cells: readonly string[] }[];
}): ReactElement {
  // The wrapper clips: `overflow: hidden` does nothing on a table, so a table with `sr-only` would still stretch the page.
  return (
    <div className="sr-only">
      <table>
        <caption>{label}</caption>
        <thead>
          <tr>
            <th scope="col">{t(locale, "admin", "usage.chart.date")}</th>
            {headers.map((h) => (
              <th key={h} scope="col">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.date}>
              <th scope="row">{dayLabel(locale, row.date)}</th>
              {row.cells.map((cell, i) => (
                <td key={i}>{cell}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Axis({ locale, days }: { readonly locale: Locale; readonly days: number }): ReactElement {
  return (
    <div className="flex justify-between text-[12px] text-muted">
      <span>{t(locale, "admin", "usage.chart.from", { days: formatNumber(locale, days) })}</span>
      <span>{t(locale, "admin", "usage.chart.today")}</span>
    </div>
  );
}

const PLOT = "box-border flex items-end border-b border-border";

/** One bar per day, scaled to the series' own peak; a day not collected or hidden has no bar. */
export function DayBars({
  locale,
  label,
  points,
  days,
  height,
  format,
}: {
  readonly locale: Locale;
  readonly label: string;
  readonly points: readonly Point[];
  readonly days: number;
  readonly height: 140 | 120 | 80 | 64;
  readonly format?: Format;
}): ReactElement {
  if (!hasValues(points)) return <NoData locale={locale} height={height} />;
  const fmt = format ?? ((v: number) => formatNumber(locale, v));
  const heights = barHeights(points);
  const hidden = points.find((p) => p.lt !== undefined)?.lt;
  return (
    <div className="flex flex-col gap-1.5">
      <div role="img" aria-label={label} className="flex flex-col gap-1.5">
        <div className={`${PLOT} ${gapClass(days)}`} style={{ height }}>
          {heights.map((h, i) => (
            <div
              key={points.at(i)?.date}
              className={`min-w-0 flex-[1_1_0] rounded-t-[3px] bg-accent${h ? " min-h-0.5" : ""}`}
              style={{ height: `${String(h ?? 0)}%` }}
            />
          ))}
        </div>
        <Axis locale={locale} days={days} />
      </div>
      <ChartTable
        locale={locale}
        label={label}
        headers={[t(locale, "admin", "usage.chart.value")]}
        rows={points.map((p) => ({ date: p.date, cells: [pointText(locale, p, fmt)] }))}
      />
      {hidden !== undefined && <HiddenLegend locale={locale} k={hidden} kind="days" />}
    </div>
  );
}

/** Requests per day, MCP (`muted`) on top of API (`accent`), the two scaled together. */
export function StackedBars({
  locale,
  label,
  api,
  mcp,
  days,
}: {
  readonly locale: Locale;
  readonly label: string;
  readonly api: readonly Point[];
  readonly mcp: readonly Point[];
  readonly days: number;
}): ReactElement {
  const both = api.map((p, i) => ({ date: p.date, a: p.value, m: mcp.at(i)?.value ?? null }));
  if (!both.some((d) => d.a !== null || d.m !== null)) return <NoData locale={locale} height={140} />;
  const total = (d: { a: number | null; m: number | null }): number => (d.a ?? 0) + (d.m ?? 0);
  const peak = Math.max(0, ...both.map(total));
  return (
    <div className="flex flex-col gap-1.5">
      <div role="img" aria-label={label} className="flex flex-col gap-1.5">
        <div className={`${PLOT} ${gapClass(days)}`} style={{ height: 140 }}>
          {both.map((d) => (
            <div
              key={d.date}
              className="flex min-w-0 flex-[1_1_0] flex-col overflow-hidden rounded-t-[3px]"
              style={{ height: `${String(peak > 0 ? (total(d) / peak) * 100 : 0)}%` }}
            >
              <div className="bg-muted" style={{ flex: `${String(d.m ?? 0)} 1 0` }} />
              <div className="bg-accent" style={{ flex: `${String(d.a ?? 0)} 1 0` }} />
            </div>
          ))}
        </div>
        <Axis locale={locale} days={days} />
      </div>
      <ChartTable
        locale={locale}
        label={label}
        headers={[t(locale, "admin", "usage.chart.api"), t(locale, "admin", "usage.chart.mcp")]}
        rows={both.map((d) => ({
          date: d.date,
          cells: [d.a === null ? "—" : formatNumber(locale, d.a), d.m === null ? "—" : formatNumber(locale, d.m)],
        }))}
      />
    </div>
  );
}

/** A 24 px row sparkline (min 120 px wide, 1 px gaps), scaled to the row's own peak; the row's text gives the total. */
export function Sparkline({ points }: { readonly points: readonly Point[] }): ReactElement {
  const heights = barHeights(points);
  return (
    <div aria-hidden="true" className={`flex h-6 min-w-[72px] items-end ${points.length > 30 ? "" : "gap-px"}`}>
      {heights.map((h, i) => (
        <div
          key={points.at(i)?.date}
          className="flex-[1_1_0] rounded-[1px] bg-accent"
          style={{ height: `${String(h ?? 0)}%` }}
        />
      ))}
    </div>
  );
}
