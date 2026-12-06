import type { ReactElement, ReactNode } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { AdminMetrics } from "@/lib/queries/admin";

import { CARD, H2 } from "./admin-card";
import { money } from "./admin-tiles";

/** The placeholder box of Admin.dc.html: 200 px high, `panel` fill, 1px `line` border, radius 12, padding 12. */
const BOX = "box-border h-[200px] rounded-xl border border-border bg-panel p-3";
const SUMMARY = "m-0 text-[13px] leading-[1.6] text-muted";

function ChartCard({ title, children }: { readonly title: string; readonly children: ReactNode }): ReactElement {
  return (
    <div className={`${CARD} min-w-0 flex-[1_1_420px]`}>
      <div className="flex flex-col gap-2.5">
        <h2 className={H2}>{title}</h2>
        {children}
      </div>
    </div>
  );
}

/** AI cost per day (thirty bars, oldest first) and the AWS month total, which the API gives only as a total. */
export function CostChart({ locale, data }: { readonly locale: Locale; readonly data: AdminMetrics }): ReactElement {
  const days = data.cost_by_day;
  const peak = Math.max(...days.map((day) => day.ai_usd), 0);
  const total = money(
    locale,
    days.reduce((sum, day) => sum + day.ai_usd, 0),
    2,
  );
  const awsMonth = data.aws_spend.month_usd ?? null;
  return (
    <ChartCard title={t(locale, "admin", "charts.cost")}>
      <div
        role="img"
        aria-label={t(locale, "admin", "charts.costLabel", { total })}
        className={`${BOX} flex items-end gap-[3px]`}
      >
        {days.map((day) => (
          <span
            key={day.date}
            aria-hidden="true"
            className={`min-h-[2px] min-w-0 flex-1 rounded-t-sm ${day.ai_usd > 0 ? "bg-accent-text" : "bg-border"}`}
            style={{ height: `${String(peak > 0 ? (day.ai_usd / peak) * 100 : 0)}%` }}
          />
        ))}
      </div>
      <p className={SUMMARY}>
        {t(locale, "admin", "charts.costTotal", { amount: total })} ·{" "}
        {awsMonth === null
          ? t(locale, "admin", "charts.awsMonthNone")
          : t(locale, "admin", "charts.awsMonth", { amount: money(locale, awsMonth, 2) })}
      </p>
    </ChartCard>
  );
}

const SERIES = [
  { key: "mcp_calls", label: "mcp", color: "text-accent-text", dash: undefined },
  { key: "ai_runs", label: "aiRuns", color: "text-text", dash: "6 4" },
  { key: "tailorings", label: "tailorings", color: "text-warning", dash: "1 5" },
] as const;

const W = 300;
const H = 100;
const PAD = 3;

function points(values: readonly number[], peak: number): string {
  const step = W / Math.max(values.length - 1, 1);
  const y = (v: number): number => H - PAD - (peak > 0 ? (v / peak) * (H - 2 * PAD) : 0);
  return values.map((v, i) => `${String(i * step)},${String(y(v))}`).join(" ");
}

function Legend({ locale, series }: { readonly locale: Locale; readonly series: Series[] }): ReactElement {
  return (
    <ul className={`${SUMMARY} flex list-none flex-wrap gap-x-4 gap-y-1 p-0`}>
      {series.map((s) => (
        <li key={s.key} className="flex items-center gap-2">
          <svg width="24" height="8" viewBox="0 0 24 8" aria-hidden="true" className={s.color}>
            <line
              x1="0"
              y1="4"
              x2="24"
              y2="4"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeDasharray={s.dash}
            />
          </svg>
          {t(locale, "admin", `charts.${s.label}`)} ·{" "}
          {t(locale, "admin", "charts.peak", { count: formatNumber(locale, Math.max(...s.values, 0)) })}
        </li>
      ))}
    </ul>
  );
}

type Series = (typeof SERIES)[number] & { values: number[] };

/** MCP calls, AI runs and tailorings per day on one scale: three lines told apart by dash as well as colour. */
export function UsageChart({ locale, data }: { readonly locale: Locale; readonly data: AdminMetrics }): ReactElement {
  const series: Series[] = SERIES.map((s) => ({ ...s, values: data.usage_by_day.map((day) => day[s.key]) }));
  const peak = Math.max(...series.flatMap((s) => s.values), 0);
  const [mcp = "0", ai = "0", tailorings = "0"] = series.map((s) =>
    formatNumber(
      locale,
      s.values.reduce((a, b) => a + b, 0),
    ),
  );
  return (
    <ChartCard title={t(locale, "admin", "charts.usage")}>
      <div role="img" aria-label={t(locale, "admin", "charts.usageLabel", { mcp, ai, tailorings })} className={BOX}>
        <svg
          viewBox={`0 0 ${String(W)} ${String(H)}`}
          preserveAspectRatio="none"
          aria-hidden="true"
          className="h-full w-full overflow-visible"
        >
          {series.map((s) => (
            <polyline
              key={s.key}
              points={points(s.values, peak)}
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeDasharray={s.dash}
              vectorEffect="non-scaling-stroke"
              className={s.color}
            />
          ))}
        </svg>
      </div>
      <Legend locale={locale} series={series} />
    </ChartCard>
  );
}
