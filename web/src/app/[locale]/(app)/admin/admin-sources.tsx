import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { AdminMetrics } from "@/lib/queries/admin";

import { JOB_SOURCES } from "../../(public)/sources/sources-data";
import { CARD, H2 } from "./admin-card";

export const CHIP = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px]";
export const TH = "border-b border-border px-3 py-2";
export const TD = "border-b border-border px-3 py-2.5 text-[14px]";

/**
 * Status chip: OK is the neutral `chip` of the render; "Interrupted" (the run died before this source finished) uses the
 * danger tokens like "Failed"; "Running" (a source whose part of the run is unfinished) is the
 * render's accent "Retrying" chip; the others are built from the warning and danger tokens.
 */
export function statusChip(locale: Locale, status: string, running: boolean): ReactElement {
  if (status === "interrupted") {
    return (
      <span className={`${CHIP} bg-danger-soft font-semibold text-danger`}>
        {t(locale, "admin", "ingestion.interrupted")}
      </span>
    );
  }
  if (running) {
    return (
      <span className={`${CHIP} bg-accent-soft font-semibold text-accent-text`}>
        {t(locale, "admin", "ingestion.running")}
      </span>
    );
  }
  if (status === "not_reached") {
    return (
      <span className={`${CHIP} bg-warning-soft font-semibold text-warning`}>
        {t(locale, "admin", "ingestion.notReached")}
      </span>
    );
  }
  if (status === "failed") {
    return (
      <span className={`${CHIP} bg-danger-soft font-semibold text-danger`}>
        {t(locale, "admin", "ingestion.failed")}
      </span>
    );
  }
  if (status === "partial") {
    return (
      <span className={`${CHIP} bg-warning-soft font-semibold text-warning`}>
        {t(locale, "admin", "ingestion.partial")}
      </span>
    );
  }
  const label = status === "ok" ? t(locale, "admin", "ingestion.ok") : status;
  return <span className={`${CHIP} bg-chip font-medium text-muted`}>{label}</span>;
}

/**
 * The source id is a data key (`greenhouse`, `getonbrd`); the design shows its public name, taken from the Sources page's
 * list. An id that list does not know keeps the id, capitalised.
 */
export function sourceName(source: string): string {
  const known = JOB_SOURCES.find((s) => s.key === source);
  return known?.name ?? source.charAt(0).toUpperCase() + source.slice(1);
}

const WHEN: Intl.DateTimeFormatOptions = { dateStyle: "medium", timeStyle: "short" };
const TIME: Intl.DateTimeFormatOptions = { timeStyle: "short" };

/** The render's "Last run" is a time; a run from an earlier day keeps its date so it cannot be misread. */
export function lastRun(locale: Locale, at: string, now: string): string {
  const [run, today] = [new Date(at), new Date(now)];
  return formatDate(locale, run, run.toDateString() === today.toDateString() ? TIME : WHEN);
}

type SourceRun = AdminMetrics["sources"][number];

/**
 * A source whose part of the run has not finished: its row says "Running", never its provisional outcome. Past the run's
 * time limit the API says "interrupted" instead (the run was killed), which is never "Running".
 */
export function isRunning(run: SourceRun): boolean {
  return run.finished_at === null && run.status !== "interrupted";
}

/** A later run skipped the source because it had already finished OK that day, and that skip is newer than the fetch. */
export function skippedAfterFinish(run: SourceRun): boolean {
  if (!run.last_skipped_at || !run.finished_at) return false;
  return new Date(run.last_skipped_at).getTime() > new Date(run.finished_at).getTime();
}

/** "Last ingestion run": the header line (date, jobs open, closed today) and one row per source. */
export function SourcesCard({ locale, data }: { readonly locale: Locale; readonly data: AdminMetrics }): ReactElement {
  const summary = t(locale, "admin", "ingestion.summary", {
    date: formatDate(locale, new Date(data.generated_at), WHEN),
    open: formatNumber(locale, data.jobs.open),
    closed: formatNumber(locale, data.jobs.closed_today),
  });
  return (
    <div className={CARD}>
      <div className="flex flex-col gap-2.5">
        <div className="flex flex-wrap justify-between gap-2">
          <h2 className={H2}>{t(locale, "admin", "ingestion.heading")}</h2>
          <p className="m-0 text-[13px] leading-[1.6] text-muted">{summary}</p>
        </div>
        {data.sources.length === 0 ? (
          <p className="m-0 text-[14px] text-muted">{t(locale, "admin", "ingestion.none")}</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse">
              <thead>
                <tr className="text-left text-[13px] text-muted">
                  <th className={TH}>{t(locale, "admin", "ingestion.source")}</th>
                  <th className={TH}>{t(locale, "admin", "ingestion.lastRun")}</th>
                  <th className={TH}>{t(locale, "admin", "ingestion.status")}</th>
                  <th className={TH}>{t(locale, "admin", "ingestion.jobs")}</th>
                </tr>
              </thead>
              <tbody>
                {data.sources.map((run) => (
                  <tr key={run.source}>
                    <td className={TD}>{sourceName(run.source)}</td>
                    <td className={`${TD} whitespace-nowrap`}>
                      {run.last_run_at === null || run.last_run_at === undefined
                        ? t(locale, "admin", "ingestion.never")
                        : lastRun(locale, run.last_run_at, data.generated_at)}
                      {skippedAfterFinish(run) ? (
                        <span className="block text-[12px] text-muted">{t(locale, "admin", "ingestion.skipped")}</span>
                      ) : null}
                    </td>
                    <td className={TD}>{statusChip(locale, run.status, isRunning(run))}</td>
                    <td className={TD}>{formatNumber(locale, run.jobs)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
