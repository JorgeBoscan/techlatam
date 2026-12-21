import type { ReactElement, ReactNode } from "react";

import { t, tOptional, tPlural } from "@/i18n/dictionaries";
import { formatNumber, formatRegion } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { DayBars, StackedBars } from "./usage-charts";
import { humanise, percent } from "./usage-format";
import {
  directReferrer,
  errorRate,
  ratioChange,
  type Series,
  seriesTotal,
  shown,
  splitCountries,
  type UsageOperations,
  type UsageTraffic,
} from "./usage-model";
import { Big, CardHead, ChangeChip, Eyebrow, NOTE, UsageCard } from "./usage-parts";
import { DataTable, Td, Th } from "./usage-table";

/** The Traffic tab (AdminUsage.dc.html `tabTraffic`). */

/** The page groups the design draws, in its order; any other group the API sends follows them in response order. */
const DESIGN_GROUPS = ["landing", "country", "sources", "coverage", "faq", "legal"] as const;
const COUNTRY_ROWS = 6;
const PAGE_WIDTH = "18%";
const VISITS_WIDTH = "22%";

/** A page group's label: translated when known, otherwise its key with the underscores read as spaces. */
function groupName(locale: Locale, group: string): string {
  return tOptional(locale, "admin", `usage.traffic.pages.group.${group}`) ?? humanise(group);
}

function orderedGroups(rows: UsageTraffic["by_page"]): UsageTraffic["by_page"] {
  const first = DESIGN_GROUPS.flatMap((g) => rows.filter((r) => r.group === g));
  return [...first, ...rows.filter((r) => !(DESIGN_GROUPS as readonly string[]).includes(r.group))];
}

function visitHeads(locale: Locale, width: string): ReactElement[] {
  return [
    <Th key="v" width={width} right>
      {t(locale, "admin", "usage.traffic.pages.visits")}
    </Th>,
    <Th key="c" width={width} right>
      {t(locale, "admin", "usage.traffic.pages.change")}
    </Th>,
  ];
}

function Note({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div
      role="note"
      className="flex items-start gap-2.5 rounded-[14px] border border-border bg-panel px-4 py-3 text-[14px] leading-[1.6]"
    >
      <svg
        aria-hidden="true"
        width="18"
        height="18"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        className="mt-0.5 flex-none text-muted"
      >
        <circle cx="12" cy="12" r="9" />
        <path d="M12 11v5M12 8h.01" />
      </svg>
      <span>
        <strong>{t(locale, "admin", "usage.traffic.noteTitle")}</strong> {t(locale, "admin", "usage.traffic.noteBody")}
      </span>
    </div>
  );
}

function SeriesCard({
  locale,
  series,
  eyebrow,
  note,
  label,
  days,
}: {
  readonly locale: Locale;
  readonly series: Series;
  readonly eyebrow: string;
  readonly note: string;
  readonly label: string;
  readonly days: number;
}): ReactElement {
  const now = shown(seriesTotal(series));
  return (
    <UsageCard grow="flex-[1_1_380px]">
      <Eyebrow>{eyebrow}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <Big>{now === null ? "—" : formatNumber(locale, now)}</Big>
        <ChangeChip locale={locale} change={series.change} />
      </div>
      <p className={NOTE}>{note}</p>
      <DayBars locale={locale} label={label} points={series.points} days={days} height={120} />
    </UsageCard>
  );
}

function PagesTable({ locale, data }: { readonly locale: Locale; readonly data: UsageTraffic }): ReactElement {
  const rows = orderedGroups(data.by_page);
  const whole = rows.reduce((sum, r) => sum + r.visits, 0);
  return (
    <UsageCard grow="">
      <CardHead title={t(locale, "admin", "usage.traffic.pages.title")} />
      <DataTable
        locale={locale}
        head={[
          <Th key="p" width="34%">
            {t(locale, "admin", "usage.traffic.pages.page")}
          </Th>,
          ...visitHeads(locale, PAGE_WIDTH),
          <Th key="s" width="30%">
            {t(locale, "admin", "usage.traffic.pages.share")}
          </Th>,
        ]}
        rows={rows.map((r) => {
          const share = whole === 0 ? 0 : Math.round((r.visits / whole) * 100);
          return (
            <tr key={r.group}>
              <Th row>{groupName(locale, r.group)}</Th>
              <Td right>{formatNumber(locale, r.visits)}</Td>
              <Td right>
                <ChangeChip locale={locale} change={ratioChange(r.visits, r.previous)} />
              </Td>
              <Td>
                <div className="flex min-w-[120px] items-center gap-2">
                  <div className="h-2 flex-[1_1_auto] rounded-[4px] bg-panel">
                    <div className="h-2 rounded-[4px] bg-accent" style={{ width: `${String(share)}%` }} />
                  </div>
                  <span className="w-9 text-right text-[12px] text-muted">{percent(locale, share)}</span>
                </div>
              </Td>
            </tr>
          );
        })}
      />
    </UsageCard>
  );
}

function CountryName({ locale, code }: { readonly locale: Locale; readonly code: string }): ReactElement {
  return (
    <span className="inline-flex items-center gap-2">
      <span className="w-[22px] font-mono text-[12px] text-muted">{code}</span>
      {formatRegion(locale, code)}
    </span>
  );
}

function VisitRow({
  name,
  visits,
  previous,
  locale,
}: {
  readonly name: ReactNode;
  readonly visits: number | null;
  readonly previous: number | null;
  readonly locale: Locale;
}): ReactElement {
  return (
    <tr>
      <Th row>{name}</Th>
      <Td right>{visits === null ? "—" : formatNumber(locale, visits)}</Td>
      <Td right>
        <ChangeChip locale={locale} change={ratioChange(visits, previous)} />
      </Td>
    </tr>
  );
}

function CountriesTable({ locale, data }: { readonly locale: Locale; readonly data: UsageTraffic }): ReactElement {
  const { named, other } = splitCountries(data.by_country, COUNTRY_ROWS);
  return (
    <UsageCard grow="flex-[1_1_380px]">
      <CardHead title={t(locale, "admin", "usage.traffic.countries.title")} />
      <DataTable
        locale={locale}
        head={[
          <Th key="c" width="56%">
            {t(locale, "admin", "usage.traffic.countries.country")}
          </Th>,
          ...visitHeads(locale, VISITS_WIDTH),
        ]}
        rows={[
          ...named.map((r) => (
            <VisitRow
              key={r.country}
              locale={locale}
              name={<CountryName locale={locale} code={r.country} />}
              visits={r.visits}
              previous={r.previous}
            />
          )),
          ...(other
            ? [
                <VisitRow
                  key="other"
                  locale={locale}
                  name={
                    <span className="inline-flex items-center gap-2">
                      <span className="w-[22px]" />
                      {tPlural(locale, "admin", "usage.traffic.countries.other", other.count)}
                    </span>
                  }
                  visits={other.visits}
                  previous={null}
                />,
              ]
            : []),
        ]}
      />
    </UsageCard>
  );
}

function ReferrersTable({ locale, data }: { readonly locale: Locale; readonly data: UsageTraffic }): ReactElement {
  const direct = directReferrer(data.visits, data.by_referrer);
  return (
    <UsageCard grow="flex-[1_1_380px]">
      <CardHead title={t(locale, "admin", "usage.traffic.referrers.title")} />
      <DataTable
        locale={locale}
        head={[
          <Th key="s" width="56%">
            {t(locale, "admin", "usage.traffic.referrers.site")}
          </Th>,
          ...visitHeads(locale, VISITS_WIDTH),
        ]}
        rows={[
          ...data.by_referrer.map((r) => (
            <VisitRow
              key={r.host}
              locale={locale}
              name={r.host === "other" ? t(locale, "admin", "usage.traffic.referrers.other") : r.host}
              visits={r.visits}
              previous={r.previous}
            />
          )),
          <VisitRow
            key="direct"
            locale={locale}
            name={t(locale, "admin", "usage.traffic.referrers.direct")}
            visits={direct.visits}
            previous={direct.previous}
          />,
        ]}
      />
    </UsageCard>
  );
}

/** API and MCP requests per day (the same figures as Operations, from its cache), with the error rate in words. */
function RequestsCard({
  locale,
  traffic,
  ops,
  days,
}: {
  readonly locale: Locale;
  readonly traffic: UsageTraffic;
  readonly ops: UsageOperations | undefined;
  readonly days: number;
}): ReactElement {
  const { api_requests: api, mcp_requests: mcp } = traffic;
  const sum = (a: number | null, b: number | null): number | null => (a === null || b === null ? null : a + b);
  const now = sum(api.total, mcp.total);
  const rate = ops ? errorRate(ops.requests).rate : null;
  return (
    <UsageCard grow="">
      <CardHead
        title={t(locale, "admin", "usage.ops.requests.title")}
        aside={
          <div className="flex flex-wrap gap-x-4 gap-y-1.5 text-[13px] text-muted">
            <span className="inline-flex items-center gap-1.5">
              <span aria-hidden="true" className="h-2.5 w-2.5 rounded-[3px] bg-accent" />
              {t(locale, "admin", "usage.ops.requests.api")}
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span aria-hidden="true" className="h-2.5 w-2.5 rounded-[3px] bg-muted" />
              {t(locale, "admin", "usage.ops.requests.mcp")}
            </span>
          </div>
        }
      />
      <div className="flex items-baseline gap-2">
        <Big>{now === null ? "—" : formatNumber(locale, now)}</Big>
        <ChangeChip locale={locale} change={ratioChange(now, sum(api.previous_total, mcp.previous_total))} />
        <span className="text-[14px] text-muted">
          {t(locale, "admin", "usage.ops.requests.line", { rate: rate === null ? "—" : percent(locale, rate, 1) })}
        </span>
      </div>
      <StackedBars
        locale={locale}
        label={t(locale, "admin", "usage.ops.requests.label")}
        api={api.points}
        mcp={mcp.points}
        days={days}
      />
    </UsageCard>
  );
}

export function TrafficTab({
  locale,
  data,
  ops,
  days,
  generated,
}: {
  readonly locale: Locale;
  readonly data: UsageTraffic;
  readonly ops: UsageOperations | undefined;
  readonly days: number;
  readonly generated: ReactNode;
}): ReactElement {
  return (
    <div className="flex flex-col gap-5">
      {generated}
      <Note locale={locale} />
      <div className="flex flex-wrap gap-4">
        <SeriesCard
          locale={locale}
          series={data.visits}
          eyebrow={t(locale, "admin", "usage.traffic.visits")}
          note={t(locale, "admin", "usage.traffic.visitsNote")}
          label={t(locale, "admin", "usage.traffic.visitsLabel")}
          days={days}
        />
        <SeriesCard
          locale={locale}
          series={data.unique_visitors}
          eyebrow={t(locale, "admin", "usage.traffic.visitors")}
          note={t(locale, "admin", "usage.traffic.visitorsNote")}
          label={t(locale, "admin", "usage.traffic.visitorsLabel")}
          days={days}
        />
      </div>
      <PagesTable locale={locale} data={data} />
      <div className="flex flex-wrap gap-4">
        <CountriesTable locale={locale} data={data} />
        <ReferrersTable locale={locale} data={data} />
      </div>
      <RequestsCard locale={locale} traffic={data} ops={ops} days={days} />
    </div>
  );
}
