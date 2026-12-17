"use client";

import { notFound } from "next/navigation";
import { type ReactElement, type ReactNode, useRef } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type AdminSources, type AdminSourceStatus, useAdminSources } from "@/lib/queries/admin";
import { useSession } from "@/lib/queries/me";

import { CARD, H1, H2 } from "../admin-card";
import { AdminFrame } from "../admin-frame";
import { isRunning, LastRunTime, skippedAfterFinish, SourceStatus } from "../admin-sources";
import { sourceName, TD, TH } from "../admin-table";
import { SourceFailuresDialog, useFailuresDialog } from "../source-failures-dialog";
import { RerunDialog } from "./rerun-dialog";
import { timeLeft } from "./time-left";
import { useFocusFallback } from "./use-focus-fallback";
import { type RerunFlow, useRerunFlow } from "./use-rerun-flow";

/** What a row's last cell shows: nothing (a disabled source), a disabled button saying why, or Re-run. */
type Action =
  { readonly kind: "none" } | { readonly kind: "blocked"; readonly label: string } | { readonly kind: "rerun" };

function actionOf(locale: Locale, s: AdminSourceStatus, now: string): Action {
  if (!s.enabled) return { kind: "none" };
  if ((s.run && isRunning(s.run)) || s.rerun?.state === "running") {
    return { kind: "blocked", label: t(locale, "admin", "sources.running") };
  }
  const wait = timeLeft(locale, s.next_rerun_at, now);
  if (wait) return { kind: "blocked", label: t(locale, "admin", "sources.availableIn", { time: wait }) };
  if (s.rerun?.state === "starting") return { kind: "blocked", label: t(locale, "admin", "sources.starting") };
  return { kind: "rerun" };
}

/** The Overview row's "Last run" cell: a time (a date when older than today), "Never", and the skipped note. */
function LastRun({ locale, s, now }: { readonly locale: Locale; readonly s: AdminSourceStatus; readonly now: string }) {
  const at = s.run?.last_run_at;
  return (
    <>
      {at ? <LastRunTime locale={locale} at={at} now={now} /> : t(locale, "admin", "ingestion.never")}
      {s.run && skippedAfterFinish(s.run) ? (
        <span className="block text-[12px] text-muted">{t(locale, "admin", "ingestion.skipped")}</span>
      ) : null}
    </>
  );
}

/** AdminUsers.dc.html's outline button (radius 8, 14 / 600, 44 px built); a blocked one is `aria-disabled`, never `disabled`. */
function RerunButton({
  locale,
  s,
  now,
  flow,
}: {
  readonly locale: Locale;
  readonly s: AdminSourceStatus;
  readonly now: string;
  readonly flow: RerunFlow;
}): ReactElement | null {
  const action = actionOf(locale, s, now);
  if (action.kind === "none") return null;
  const name = sourceName(s.source);
  const blocked = action.kind === "blocked";
  return (
    <button
      type="button"
      aria-disabled={blocked}
      aria-label={blocked ? `${name}: ${action.label}` : t(locale, "admin", "sources.rerunLabel", { source: name })}
      onClick={(event) => {
        if (!blocked) flow.open(s.source, event.currentTarget);
      }}
      className={PAGE_SECONDARY_BUTTON}
    >
      {blocked ? action.label : t(locale, "admin", "sources.rerun")}
    </button>
  );
}

interface RowProps {
  readonly locale: Locale;
  readonly data: AdminSources;
  readonly flow: RerunFlow;
  readonly onFailures: (source: string, trigger: HTMLElement) => void;
}

/** The Overview card's table (same `TH` / `TD`) with an Actions column; at 390 it scrolls inside its card, as the Overview's and the Users table do. */
function SourcesTable({ locale, data, flow, onFailures }: RowProps): ReactElement {
  return (
    <div className="relative overflow-x-auto">
      <table className="w-full border-collapse" aria-label={t(locale, "admin", "sources.tableLabel")}>
        <thead>
          <tr className="text-left text-[13px] text-muted">
            <th scope="col" className={TH}>
              {t(locale, "admin", "ingestion.source")}
            </th>
            <th scope="col" className={TH}>
              {t(locale, "admin", "ingestion.lastRun")}
            </th>
            <th scope="col" className={TH}>
              {t(locale, "admin", "ingestion.status")}
            </th>
            <th scope="col" className={TH}>
              {t(locale, "admin", "ingestion.jobs")}
            </th>
            <th scope="col" className={`${TH} text-right`}>
              <span className="sr-only">{t(locale, "admin", "sources.actions")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {data.sources.map((s) => (
            <tr key={s.source}>
              <td className={TD}>{sourceName(s.source)}</td>
              <td className={TD}>
                <LastRun locale={locale} s={s} now={data.generated_at} />
              </td>
              <td className={TD}>
                <SourceStatus
                  locale={locale}
                  source={s.source}
                  enabled={s.enabled}
                  note={s.note}
                  run={s.run}
                  rerun={s.rerun}
                  onFailures={onFailures}
                />
              </td>
              <td className={TD}>{s.run ? formatNumber(locale, s.run.jobs) : t(locale, "admin", "users.none")}</td>
              <td className={`${TD} text-right`}>
                <RerunButton locale={locale} s={s} now={data.generated_at} flow={flow} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The Overview card's frame around the table, and the re-run rule under it. */
function SourcesList({ locale, data, flow, onFailures }: RowProps): ReactElement {
  const note =
    data.cooldown_hours > 0
      ? t(locale, "admin", "sources.cooldownNote", { hours: data.cooldown_hours })
      : t(locale, "admin", "sources.noCooldown");
  const heading = useRef<HTMLHeadingElement>(null);
  const focus = useFocusFallback(heading);
  return (
    <>
      <div className={CARD} {...focus}>
        <div className="flex flex-col gap-2.5">
          <h2
            ref={heading}
            tabIndex={-1}
            className={`${H2} focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text`}
          >
            {t(locale, "admin", "ingestion.heading")}
          </h2>
          <SourcesTable locale={locale} data={data} flow={flow} onFailures={onFailures} />
        </div>
      </div>
      <p className="m-0 text-[13px] leading-[1.6] text-muted">{note}</p>
    </>
  );
}

function LoadError({ locale, retry }: { readonly locale: Locale; readonly retry: () => void }): ReactElement {
  return (
    <div role="alert" className={`${CARD} flex flex-col items-start gap-3`}>
      <h2 className={H2}>{t(locale, "admin", "sources.loadError.heading")}</h2>
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "sources.loadError.body")}</p>
      <button type="button" onClick={retry} className={PAGE_SECONDARY_BUTTON}>
        {t(locale, "admin", "sources.loadError.retry")}
      </button>
    </div>
  );
}

/**
 * Admin Sources: every configured source with its last run and a Re-run button. The page is a convenience, never the
 * guard: the API answers a user session and every personal token with 403, and a 403 here shows the not-found page.
 */
export function AdminSourcesTab({ locale }: { readonly locale: Locale }): ReactElement | null {
  const session = useSession();
  const isAdmin = session.data?.role === "admin";
  const sources = useAdminSources(isAdmin);
  const flow = useRerunFlow(locale, sources.data);
  const failures = useFailuresDialog();
  const shown = sources.data ? flow.withStarted(sources.data) : undefined;

  if (session.isPending) return null;
  if (session.data && !isAdmin) notFound();
  if (sources.error instanceof ApiError && sources.error.status === 403) notFound();

  let body: ReactNode;
  if (shown) {
    body = (
      <>
        <SourcesList locale={locale} data={shown} flow={flow} onFailures={failures.open} />
        <RerunDialog locale={locale} flow={flow} cooldownHours={shown.cooldown_hours} />
        <SourceFailuresDialog locale={locale} dialog={failures} />
      </>
    );
  } else if (sources.isError) {
    body = <LoadError locale={locale} retry={() => void sources.refetch()} />;
  } else {
    body = (
      <p role="status" className="m-0 text-[14px] text-muted">
        {t(locale, "admin", "sources.loading")}
      </p>
    );
  }
  return (
    <AdminFrame locale={locale} current="sources">
      <h1 className={H1}>{t(locale, "admin", "sources.heading")}</h1>
      {body}
    </AdminFrame>
  );
}
