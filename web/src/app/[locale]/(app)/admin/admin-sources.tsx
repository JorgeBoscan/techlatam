import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { AdminMetrics } from "@/lib/queries/admin";

import { CARD, H2 } from "./admin-card";
import { CHIP, sourceName, TD, TH } from "./admin-table";
import { SourceFailuresDialog, useFailuresDialog } from "./source-failures-dialog";

export { CHIP, sourceName, TD, TH };

/** What opens the failure dialog from a Partial or Failed chip: the source and the callback given the chip as the trigger. */
export interface FailuresLink {
  readonly source: string;
  readonly open: (trigger: HTMLElement) => void;
}

/**
 * Partial and Failed are buttons that open the failure dialog (the chip keeps its look, gains an underline on hover and
 * the shared focus ring, and a 44 px hit area through an invisible `::after`).
 */
function failureChip(locale: Locale, label: string, tone: string, link: FailuresLink | undefined): ReactElement {
  const classes = `${CHIP} font-semibold ${tone}`;
  if (!link) return <span className={classes}>{label}</span>;
  return (
    <button
      type="button"
      aria-haspopup="dialog"
      aria-label={t(locale, "admin", "sources.failuresOpen", { status: label, source: sourceName(link.source) })}
      onClick={(event) => {
        link.open(event.currentTarget);
      }}
      className={`${classes} relative cursor-pointer hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text after:absolute after:-inset-x-1 after:-inset-y-[11px] after:content-['']`}
    >
      {label}
    </button>
  );
}

/**
 * Status chip: OK is the neutral `chip` of the render; "Interrupted" (the run died before this source finished) uses the
 * danger tokens like "Failed"; "Running" (a source whose part of the run is unfinished) is the
 * render's accent "Retrying" chip; the others are built from the warning and danger tokens.
 */
export function statusChip(locale: Locale, status: string, running: boolean, failures?: FailuresLink): ReactElement {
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
    return failureChip(locale, t(locale, "admin", "ingestion.failed"), "bg-danger-soft text-danger", failures);
  }
  if (status === "partial") {
    return failureChip(locale, t(locale, "admin", "ingestion.partial"), "bg-warning-soft text-warning", failures);
  }
  const label = status === "ok" ? t(locale, "admin", "ingestion.ok") : status;
  return <span className={`${CHIP} bg-chip font-medium whitespace-nowrap text-muted`}>{label}</span>;
}

const WHEN: Intl.DateTimeFormatOptions = { dateStyle: "medium", timeStyle: "short" };
const TIME: Intl.DateTimeFormatOptions = { timeStyle: "short" };

/** The render's "Last run" is a time; a run from an earlier day keeps its date so it cannot be misread. */
export function lastRun(locale: Locale, at: string, now: string): string {
  const [run, today] = [new Date(at), new Date(now)];
  return formatDate(locale, run, run.toDateString() === today.toDateString() ? TIME : WHEN);
}

/** The phone's "Dec 6, 10:15": month, day, 24 h time (no AM/PM, so the column stays narrow), no year, in the locale's order. */
const SHORT: Intl.DateTimeFormatOptions = {
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
};

/**
 * A "Last run" cell's time. Under 641 px the short date on one line (the full one wrapped word by word in the table's
 * narrow column); from 641 px the existing full date. Both are in the markup and CSS picks one, so nothing shifts.
 */
export function LastRunTime({
  locale,
  at,
  now,
}: {
  readonly locale: Locale;
  readonly at: string;
  readonly now: string;
}): ReactElement {
  return (
    <>
      <span className="whitespace-nowrap min-[641px]:hidden">{formatDate(locale, new Date(at), SHORT)}</span>
      <span className="hidden whitespace-nowrap min-[641px]:inline">{lastRun(locale, at, now)}</span>
    </>
  );
}

type SourceRun = AdminMetrics["sources"][number];

/** What a row's status cell needs; both admin views build it from their own row shape. */
export interface SourceStatusProps {
  readonly locale: Locale;
  readonly source: string;
  readonly enabled: boolean;
  readonly note?: string | undefined;
  readonly run: { readonly status: string; readonly finished_at?: string | null | undefined } | null | undefined;
  /** The Sources tab only: a re-run waiting to start, or one the queue dropped. */
  readonly rerun?: { readonly state: "starting" | "running" | "dropped" } | undefined;
  /**
   * The Overview's note keeps 160 px, two lines at 390 (the table scrolls inside its card); the Sources tab, whose
   * Actions column leaves less room, keeps 112 px so Status is whole in the card's first view (v1-28).
   */
  readonly wideNote?: boolean | undefined;
  /** Opens the failure dialog; without it Partial and Failed are plain chips. */
  readonly onFailures?: ((source: string, trigger: HTMLElement) => void) | undefined;
}

/** "Disabled" and the data's note under it. */
function DisabledStatus({
  locale,
  note,
  wideNote,
}: Pick<SourceStatusProps, "locale" | "note" | "wideNote">): ReactElement {
  return (
    <div>
      <span className={`${CHIP} bg-chip font-medium whitespace-nowrap text-muted`}>
        {t(locale, "admin", "sources.disabled")}
      </span>
      {note ? (
        <span className={`mt-1 block ${wideNote ? "min-w-40" : "min-w-28"} text-[12px] break-words text-muted`}>
          {note}
        </span>
      ) : null}
    </div>
  );
}

/**
 * The status cell of both admin views. A source switched off in the data reads "Disabled" (and the data's note under
 * it) whatever its last run said; a queued re-run reads Starting (the render's accent "Retrying" chip), one the queue
 * dropped reads Dropped (warning tokens) with a line saying so; everything else is the run's own chip. No render shows
 * these states: they are built from the chip, text-12 and token classes of the table (DECISIONS 2026-12-16).
 */
export function SourceStatus(props: SourceStatusProps): ReactElement | null {
  const { locale, source, enabled, note, run, rerun, onFailures, wideNote } = props;
  if (!enabled) return <DisabledStatus locale={locale} note={note} wideNote={wideNote} />;
  if (rerun?.state === "starting") {
    return (
      <span className={`${CHIP} bg-accent-soft font-semibold text-accent-text`}>
        {t(locale, "admin", "sources.starting")}
      </span>
    );
  }
  if (rerun?.state === "dropped") {
    return (
      <div>
        <span className={`${CHIP} bg-warning-soft font-semibold text-warning`}>
          {t(locale, "admin", "sources.dropped")}
        </span>
        <span className="mt-1 block text-[12px] text-muted">{t(locale, "admin", "sources.droppedNote")}</span>
      </div>
    );
  }
  if (!run) return null;
  const link = onFailures
    ? {
        source,
        open: (trigger: HTMLElement) => {
          onFailures(source, trigger);
        },
      }
    : undefined;
  return statusChip(locale, run.status, run.finished_at === null && run.status !== "interrupted", link);
}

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
  const dialog = useFailuresDialog();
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
                    <td className={TD}>
                      {run.last_run_at === null || run.last_run_at === undefined ? (
                        t(locale, "admin", "ingestion.never")
                      ) : (
                        <LastRunTime locale={locale} at={run.last_run_at} now={data.generated_at} />
                      )}
                      {skippedAfterFinish(run) ? (
                        <span className="block text-[12px] text-muted">{t(locale, "admin", "ingestion.skipped")}</span>
                      ) : null}
                    </td>
                    <td className={TD}>
                      <SourceStatus
                        locale={locale}
                        source={run.source}
                        enabled={run.enabled}
                        note={run.note}
                        run={run}
                        wideNote
                        onFailures={dialog.open}
                      />
                    </td>
                    <td className={TD}>{formatNumber(locale, run.jobs)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
      <SourceFailuresDialog locale={locale} dialog={dialog} />
    </div>
  );
}
