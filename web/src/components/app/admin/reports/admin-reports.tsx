"use client";

import type { UseQueryResult } from "@tanstack/react-query";
import { notFound } from "next/navigation";
import type { ReactElement } from "react";
import { useState } from "react";

import { CARD, H1, H2 } from "@/app/[locale]/(app)/admin/admin-card";
import { AdminFrame } from "@/app/[locale]/(app)/admin/admin-frame";
import { buttonClass } from "@/components/app/job/job-detail-parts";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import {
  type AdminReportGroup,
  type AdminReportList,
  type ReportsTab,
  useAdminReports,
  useResolveReports,
} from "@/lib/queries/admin";
import { useSession } from "@/lib/queries/me";

import { JobFacts } from "./job-facts";

type Outcome = "resolved" | "not_a_problem";

const TH = "border-b border-border px-3 py-2 text-left text-[13px] font-bold text-muted";
const TD = "border-b border-border px-3 py-2.5 text-[14px]";
const CHIP = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px]";
const SECONDARY_BUTTON = buttonClass("small", "secondary");
const PRIMARY_BUTTON = buttonClass("small", "primary");

function StatusChip({
  locale,
  status,
}: {
  readonly locale: Locale;
  readonly status: AdminReportGroup["status"];
}): ReactElement {
  const tone = status === "open" ? "bg-accent-soft font-semibold text-accent-text" : "bg-chip font-medium text-muted";
  return <span className={`${CHIP} ${tone}`}>{t(locale, "admin", `reports.status.${status}`)}</span>;
}

/** The table of one tab (AdminReports.dc.html): Job as "Title · Company", the most frequent problem, the count, the first date, the status, and "Open". */
function ReportsTable({
  locale,
  groups,
  selected,
  onSelect,
}: {
  readonly locale: Locale;
  readonly groups: readonly AdminReportGroup[];
  readonly selected: string | undefined;
  readonly onSelect: (jobId: string) => void;
}): ReactElement {
  const columns = ["job", "problem", "reports", "first", "status"] as const;
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse">
        <thead>
          <tr>
            {columns.map((column) => (
              <th key={column} scope="col" className={TH}>
                {t(locale, "admin", `reports.col.${column}`)}
              </th>
            ))}
            {/* `relative`: the hidden label is positioned against this cell, so it stays inside the scrolling table. */}
            <th scope="col" className={`${TH} relative`}>
              <span className="sr-only">{t(locale, "admin", "reports.openButton")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {groups.map((group) => (
            <tr key={group.job_id}>
              <td className={TD}>{`${group.title} · ${group.company}`}</td>
              <td className={TD}>{t(locale, "admin", `reports.problem.${group.problem}`)}</td>
              <td className={TD}>{group.reports}</td>
              <td className={TD}>
                {formatDate(locale, new Date(group.first_reported_at), { dateStyle: "medium", timeZone: "UTC" })}
              </td>
              <td className={TD}>
                <StatusChip locale={locale} status={group.status} />
              </td>
              <td className={TD}>
                <button
                  type="button"
                  aria-pressed={selected === group.job_id}
                  aria-label={t(locale, "admin", "reports.openLabel", { job: `${group.title} · ${group.company}` })}
                  onClick={() => {
                    onSelect(group.job_id);
                  }}
                  className={SECONDARY_BUTTON}
                >
                  {t(locale, "admin", "reports.openButton")}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** One side of the comparison: the render's dashed placeholder becomes the caption, over the job as plain text. */
function Pane({ label, children }: { readonly label: string; readonly children: ReactElement | string }): ReactElement {
  return (
    <div className="box-border flex min-w-0 flex-[1_1_300px] flex-col items-center gap-3 rounded-xl border border-border bg-panel p-3">
      <span className="rounded-[10px] border border-border bg-surface px-3 py-2 text-center text-[13px] text-muted">
        {label}
      </span>
      {children}
    </div>
  );
}

/**
 * "Report detail" (AdminReports.dc.html): the job as it looked when reported beside the job now, then the actions. "Fix
 * with a rule" is a plain link to the data repository's parsing rules, only when the server gave one (and only https);
 * the two resolve buttons are for a group that is still open.
 */
export function ReportDetail({
  locale,
  group,
  rulesUrl,
  pending,
  failed,
  onResolve,
}: {
  readonly locale: Locale;
  readonly group: AdminReportGroup;
  readonly rulesUrl?: string;
  readonly pending: boolean;
  readonly failed: boolean;
  readonly onResolve: (outcome: Outcome) => void;
}): ReactElement {
  return (
    <section className={`${CARD} flex flex-col gap-2.5`}>
      <h2 className={H2}>{t(locale, "admin", "reports.detail")}</h2>
      <div className="flex flex-wrap gap-4">
        <Pane label={t(locale, "admin", "reports.snapshot")}>
          <JobFacts locale={locale} job={group.snapshot} />
        </Pane>
        <Pane label={t(locale, "admin", "reports.now")}>
          {group.job_now ? <JobFacts locale={locale} job={group.job_now} /> : t(locale, "admin", "reports.gone")}
        </Pane>
      </div>
      <div className="flex flex-wrap gap-2">
        {rulesUrl?.startsWith("https://") && (
          <a href={rulesUrl} target="_blank" rel="noopener noreferrer" className={PRIMARY_BUTTON}>
            {t(locale, "admin", "reports.fix")}
          </a>
        )}
        {group.status === "open" &&
          (["resolved", "not_a_problem"] as const).map((outcome) => (
            <button
              key={outcome}
              type="button"
              disabled={pending}
              onClick={() => {
                onResolve(outcome);
              }}
              className={SECONDARY_BUTTON}
            >
              {t(locale, "admin", outcome === "resolved" ? "reports.resolve" : "reports.dismiss")}
            </button>
          ))}
      </div>
      {failed && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "admin", "reports.resolveError")}
        </p>
      )}
    </section>
  );
}

function Tabs({
  locale,
  tab,
  openCount,
  onTab,
}: {
  readonly locale: Locale;
  readonly tab: ReportsTab;
  readonly openCount: number;
  readonly onTab: (tab: ReportsTab) => void;
}): ReactElement {
  return (
    <div role="group" aria-label={t(locale, "admin", "reports.filterLabel")} className="flex flex-wrap gap-2">
      {(["open", "resolved"] as const).map((name) => (
        <button
          key={name}
          type="button"
          aria-pressed={tab === name}
          onClick={() => {
            onTab(name);
          }}
          className={buttonClass("small", tab === name ? "primary" : "secondary")}
        >
          {name === "open"
            ? t(locale, "admin", "reports.open", { count: openCount })
            : t(locale, "admin", "reports.resolved")}
        </button>
      ))}
    </div>
  );
}

/** The card under the tabs: the table, or what stands in for it (empty, loading, error). */
function ReportsCard({
  locale,
  tab,
  query,
  selectedId,
  onSelect,
}: {
  readonly locale: Locale;
  readonly tab: ReportsTab;
  readonly query: UseQueryResult<AdminReportList>;
  readonly selectedId: string | undefined;
  readonly onSelect: (jobId: string) => void;
}): ReactElement {
  const groups = query.data?.groups;
  return (
    <div className={CARD}>
      {groups && groups.length > 0 && (
        <ReportsTable locale={locale} groups={groups} selected={selectedId} onSelect={onSelect} />
      )}
      {groups?.length === 0 && (
        <p className="m-0 text-sm text-muted">
          {t(locale, "admin", tab === "open" ? "reports.emptyOpen" : "reports.emptyResolved")}
        </p>
      )}
      {query.isError && (
        <div role="alert" className="flex flex-col items-start gap-3">
          <h2 className={H2}>{t(locale, "admin", "reports.error.heading")}</h2>
          <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "error.body")}</p>
          <button type="button" onClick={() => void query.refetch()} className={SECONDARY_BUTTON}>
            {t(locale, "admin", "error.retry")}
          </button>
        </div>
      )}
      {query.isPending && (
        <p role="status" className="m-0 text-sm text-muted">
          {t(locale, "admin", "reports.loading")}
        </p>
      )}
    </div>
  );
}

/** The tabs, the table and the open detail, once the session is known to be an admin's. */
function ReportsPage({ locale }: { readonly locale: Locale }): ReactElement {
  const [tab, setTab] = useState<ReportsTab>("open");
  const [selectedId, setSelectedId] = useState<string | undefined>(undefined);
  const open = useAdminReports("open", true);
  const resolved = useAdminReports("resolved", tab === "resolved");
  const resolve = useResolveReports();
  const current = tab === "open" ? open : resolved;
  if (current.error instanceof ApiError && current.error.status === 403) notFound();
  const selected = current.data?.groups.find((group) => group.job_id === selectedId);
  const rulesUrl = current.data?.rules_url;

  return (
    <AdminFrame locale={locale} current="reports">
      <h1 className={H1}>{t(locale, "admin", "reports.title")}</h1>
      <Tabs
        locale={locale}
        tab={tab}
        openCount={open.data?.groups.length ?? 0}
        onTab={(next) => {
          setTab(next);
          setSelectedId(undefined);
          resolve.reset();
        }}
      />
      <ReportsCard locale={locale} tab={tab} query={current} selectedId={selectedId} onSelect={setSelectedId} />
      {selected && (
        <ReportDetail
          locale={locale}
          group={selected}
          {...(rulesUrl ? { rulesUrl } : {})}
          pending={resolve.isPending}
          failed={resolve.isError}
          onResolve={(outcome) => {
            resolve.mutate(
              { jobId: selected.job_id, outcome },
              {
                onSuccess: () => {
                  setSelectedId(undefined);
                },
              },
            );
          }}
        />
      )}
    </AdminFrame>
  );
}

/**
 * The admin Job reports page (F14, `docs/design/pages/AdminReports.dc.html`). Like the overview it is a convenience and
 * never the guard: the server answers a user session and every personal token with 403, and a 403 here shows the
 * not-found page. A user session never even asks.
 */
export function AdminReports({ locale }: { readonly locale: Locale }): ReactElement | null {
  const session = useSession();
  if (session.isPending) return null;
  if (session.data?.role !== "admin") notFound();
  return <ReportsPage locale={locale} />;
}
