import type { ReactElement, ReactNode } from "react";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { sourceName } from "../admin-table";
import { StackedBars } from "./usage-charts";
import { percent, utcDateTime } from "./usage-format";
import { errorRate, pointsChange, ratioChange, type UsageOperations } from "./usage-model";
import { ServiceSection } from "./usage-ops-service";
import { TodaySection } from "./usage-ops-today";
import { Big, CardHead, ChangeChip, NOTE, UsageCard } from "./usage-parts";
import { isHot, SpendCard, spendPercent } from "./usage-spend";

/** The Operations tab (AdminUsage.dc.html `tabOps`): the banner, sources, requests and spend, then Today and Service. */

/** True when the 5xx rate is over the configured limit (null limit: no warning). */
function errorRateHot(rate: number | null, limit: number | null): boolean {
  return rate !== null && limit !== null && rate > limit;
}

/** What warns, in the design's order: failed sources, spend over 80 %, the server-error rate, a sign-up burst. */
export function warnings(locale: Locale, data: UsageOperations): string[] {
  const out = data.sources_last_run.names_failed.map((name) =>
    t(locale, "admin", "usage.ops.banner.failed", { name: sourceName(name) }),
  );
  const aws = spendPercent(data.spend.aws_month_usd, data.spend.aws_ceiling_usd);
  if (aws !== null && isHot(aws)) {
    out.push(t(locale, "admin", "usage.ops.banner.aws", { pct: percent(locale, Math.round(aws)) }));
  }
  const ai = spendPercent(data.spend.ai_month_usd, data.spend.ai_budget_usd);
  if (ai !== null && isHot(ai)) {
    out.push(t(locale, "admin", "usage.ops.banner.ai", { pct: percent(locale, Math.round(ai)) }));
  }
  const { rate } = errorRate(data.requests);
  if (rate !== null && errorRateHot(rate, data.server_error_rate_threshold)) {
    out.push(t(locale, "admin", "usage.ops.banner.errorRate", { rate: percent(locale, rate, 1) }));
  }
  if (data.today.signup_burst) out.push(t(locale, "admin", "usage.ops.banner.burst"));
  return out;
}

function Banner({ locale, items }: { readonly locale: Locale; readonly items: readonly string[] }): ReactElement {
  return (
    <div
      role="alert"
      data-testid="usage-banner"
      className="flex items-start gap-3 rounded-[14px] border border-danger bg-danger-soft px-4 py-3.5 text-text"
    >
      <svg
        aria-hidden="true"
        width="20"
        height="20"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeLinejoin="round"
        className="mt-px flex-none text-danger"
      >
        <path d="M12 3l10 18H2z" />
        <path d="M12 10v5M12 18h.01" />
      </svg>
      <div className="flex min-w-0 flex-col gap-1">
        <strong className="text-[15px]">{tPlural(locale, "admin", "usage.ops.banner.title", items.length)}</strong>
        <span className="text-[14px] leading-[1.6]">{items.join(" · ")}</span>
      </div>
    </div>
  );
}

function SourceChip({
  locale,
  source,
}: {
  readonly locale: Locale;
  readonly source: UsageOperations["sources_last_run"]["sources"][number];
}): ReactElement {
  const tone = source.ok ? "border-border bg-surface text-text" : "border-danger bg-danger-soft text-danger";
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-[13px] font-semibold whitespace-nowrap ${tone}`}
    >
      <svg
        aria-hidden="true"
        width="14"
        height="14"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d={source.ok ? "M5 12l5 5 9-10" : "M6 6l12 12M18 6L6 18"} />
      </svg>
      {sourceName(source.name)}
      <span className="font-medium">
        ·{" "}
        {source.ok
          ? tPlural(locale, "admin", "usage.ops.sources.jobs", source.open_jobs)
          : t(locale, "admin", "usage.ops.sources.failed")}
      </span>
    </span>
  );
}

function SourcesCard({ locale, data }: { readonly locale: Locale; readonly data: UsageOperations }): ReactElement {
  const run = data.sources_last_run;
  const total = run.ok + run.failed;
  const when = run.run_finished_at;
  const summaryKey = run.failed > 0 ? "usage.ops.sources.summaryFailed" : "usage.ops.sources.summary";
  const summary =
    when === null
      ? t(locale, "admin", "usage.ops.sources.noRun")
      : t(locale, "admin", summaryKey, {
          date: utcDateTime(locale, when),
          ok: formatNumber(locale, run.ok),
          total: formatNumber(locale, total),
          failed: formatNumber(locale, run.failed),
        });
  return (
    <UsageCard grow="flex-[1_1_100%]" testId="usage-sources">
      <CardHead title={t(locale, "admin", "usage.ops.sources.title")} aside={<p className={NOTE}>{summary}</p>} />
      {run.sources.length === 0 ? (
        <p className={NOTE}>{t(locale, "admin", "usage.ops.sources.none")}</p>
      ) : (
        <div className="flex flex-wrap gap-2">
          {run.sources.map((s) => (
            <SourceChip key={s.name} locale={locale} source={s} />
          ))}
        </div>
      )}
    </UsageCard>
  );
}

function RequestsLegend({ locale }: { readonly locale: Locale }): ReactElement {
  const item = (swatch: string, label: string): ReactNode => (
    <span className="inline-flex items-center gap-1.5">
      <span aria-hidden="true" className={`h-2.5 w-2.5 rounded-[3px] ${swatch}`} />
      {label}
    </span>
  );
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1.5 text-[13px] text-muted">
      {item("bg-accent", t(locale, "admin", "usage.ops.requests.api"))}
      {item("bg-muted", t(locale, "admin", "usage.ops.requests.mcp"))}
    </div>
  );
}

/** The two request totals added; null when either is missing. */
function requestTotals(r: UsageOperations["requests"]): { total: number | null; previous: number | null } {
  const sum = (a: number | null, b: number | null): number | null => (a === null || b === null ? null : a + b);
  return { total: sum(r.api.total, r.mcp.total), previous: sum(r.api.previous_total, r.mcp.previous_total) };
}

function RequestsCard({
  locale,
  data,
  days,
}: {
  readonly locale: Locale;
  readonly data: UsageOperations;
  readonly days: number;
}): ReactElement {
  const { total, previous } = requestTotals(data.requests);
  const { rate, previous: before } = errorRate(data.requests);
  const hot = errorRateHot(rate, data.server_error_rate_threshold);
  const limit = data.server_error_rate_threshold;
  return (
    <UsageCard grow="flex-[2_1_480px]">
      <CardHead title={t(locale, "admin", "usage.ops.requests.title")} aside={<RequestsLegend locale={locale} />} />
      <div className="flex flex-wrap items-baseline gap-x-6 gap-y-2">
        <div className="flex items-baseline gap-2">
          <Big>{total === null ? "—" : formatNumber(locale, total)}</Big>
          <ChangeChip locale={locale} change={ratioChange(total, previous)} />
        </div>
        <span className="text-[14px] text-muted">{t(locale, "admin", "usage.ops.requests.count")}</span>
        <div className="flex items-baseline gap-2">
          <span className="text-[14px] whitespace-nowrap text-muted">
            {t(locale, "admin", "usage.ops.requests.errorRate")}
          </span>
          <span
            className={`text-[18px] font-bold whitespace-nowrap${hot ? " text-danger" : ""}`}
            data-testid="usage-error-rate"
          >
            {rate === null ? "—" : percent(locale, rate, 1)}
          </span>
          <ChangeChip locale={locale} change={pointsChange(rate, before)} unit="pts" />
          {hot && limit !== null && (
            <span className="inline-flex items-center rounded-full bg-danger-soft px-2.5 py-1 text-[12px] font-semibold whitespace-nowrap text-danger">
              {t(locale, "admin", "usage.ops.requests.above", { limit: percent(locale, limit, 1) })}
            </span>
          )}
        </div>
      </div>
      <StackedBars
        locale={locale}
        label={t(locale, "admin", "usage.ops.requests.label")}
        api={data.requests.api.points}
        mcp={data.requests.mcp.points}
        days={days}
      />
    </UsageCard>
  );
}

export function OperationsTab({
  locale,
  data,
  days,
  generated,
  empty,
}: {
  readonly locale: Locale;
  readonly data: UsageOperations;
  readonly days: number;
  readonly generated: ReactNode;
  readonly empty: boolean;
}): ReactElement {
  const items = warnings(locale, data);
  return (
    <div className="flex flex-col gap-5">
      {generated}
      {items.length > 0 && <Banner locale={locale} items={items} />}
      <div className="flex flex-wrap gap-4">
        <SourcesCard locale={locale} data={data} />
      </div>
      <div className="flex flex-wrap gap-4">
        <RequestsCard locale={locale} data={data} days={days} />
        <SpendCard locale={locale} spend={data.spend} />
      </div>
      <TodaySection locale={locale} data={data} empty={empty} />
      <ServiceSection locale={locale} data={data} days={days} />
    </div>
  );
}
