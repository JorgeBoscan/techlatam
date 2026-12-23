"use client";

import { notFound } from "next/navigation";
import { type ReactElement, useRef } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { Switch } from "@/components/ui/switch";
import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type AdminSources, type AdminSourceStatus, useAdminSources } from "@/lib/queries/admin";

import { CARD, H2 } from "../admin-card";
import { isRunning, LastRunTime, skippedAfterFinish, SourceStatus } from "../admin-sources";
import { sourceName, TD, TH } from "../admin-table";
import { SourceFailuresDialog, useFailuresDialog } from "../source-failures-dialog";
import { LoadError } from "./load-error";
import { RerunDialog } from "./rerun-dialog";
import { timeLeft } from "./time-left";
import { useFocusFallback } from "./use-focus-fallback";
import { type RerunFlow, useRerunFlow } from "./use-rerun-flow";
import { type SourceSwitch, useSourceSwitch } from "./use-source-switch";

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

/** The source's on/off switch (a real `role="switch"`, 44 px hit area) and, under it, why the last change was refused. */
function SwitchCell({
  locale,
  s,
  change,
}: {
  readonly locale: Locale;
  readonly s: AdminSourceStatus;
  readonly change: SourceSwitch;
}): ReactElement {
  const name = sourceName(s.source);
  const error = change.errors.get(s.source);
  return (
    <>
      <Switch
        // 44 px hit area (the control draws 22): the bare switch's `::after` reaches 42 px, so it grows by 1 px each way.
        className="after:-inset-y-3! after:-inset-x-2!"
        checked={s.enabled}
        disabled={change.pending !== undefined}
        aria-busy={change.pending === s.source || undefined}
        aria-label={t(locale, "admin", s.enabled ? "boards.turnOff" : "boards.turnOn", { source: name })}
        aria-describedby={error ? `switch-err-${s.source}` : undefined}
        onCheckedChange={(enabled) => {
          change.toggle(s.source, enabled);
        }}
      />
      {error ? (
        <p
          id={`switch-err-${s.source}`}
          role="alert"
          className="m-0 mt-1 min-w-44 max-w-[220px] text-[13px] leading-[1.4] text-danger"
        >
          {error}
        </p>
      ) : null}
    </>
  );
}

interface RowProps {
  readonly locale: Locale;
  readonly data: AdminSources;
  readonly flow: RerunFlow;
  readonly change: SourceSwitch;
  readonly onFailures: (source: string, trigger: HTMLElement) => void;
}

// The switch column is as narrow as its control: at 390 the Status column stays in the card's first view (v1-25). v1-57:
// on a phone Source, Last run and Status give up 6 px of padding each (24 px in all) so the Disabled chip, the widest,
// ends inside the card's first view instead of 21 px past it; the table still scrolls inside its card for the rest.
const SWITCH_TH = `${TH} px-1.5!`;
const SWITCH_TD = `${TD} px-1.5!`;
const SOURCE_PAD = "max-[640px]:pr-1.5!";
const LAST_RUN_PAD = "max-[640px]:px-1.5!";
const STATUS_PAD = "max-[640px]:pl-1.5!";

/** The Overview card's table (same `TH` / `TD`) with a switch and an Actions column; at 390 it scrolls inside its card. */
function SourcesTable({ locale, data, flow, change, onFailures }: RowProps): ReactElement {
  const heads = [
    ["ingestion.source", `${TH} ${SOURCE_PAD}`],
    ["boards.switch", SWITCH_TH],
    ["ingestion.lastRun", `${TH} ${LAST_RUN_PAD}`],
    ["ingestion.status", `${TH} ${STATUS_PAD}`],
    ["ingestion.jobs", TH],
  ] as const;
  return (
    <div className="relative overflow-x-auto">
      <table className="w-full border-collapse" aria-label={t(locale, "admin", "boards.tableLabel")}>
        <thead>
          <tr className="text-left text-[13px] text-muted">
            {heads.map(([head, className]) => (
              <th key={head} scope="col" className={className}>
                {t(locale, "admin", head)}
              </th>
            ))}
            <th scope="col" className={`${TH} text-right`}>
              <span className="sr-only">{t(locale, "admin", "sources.actions")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {data.sources.map((s) => (
            <tr key={s.source}>
              <td className={`${TD} ${SOURCE_PAD}`}>{sourceName(s.source)}</td>
              <td className={SWITCH_TD}>
                <SwitchCell locale={locale} s={s} change={change} />
              </td>
              <td className={`${TD} ${LAST_RUN_PAD}`}>
                <LastRun locale={locale} s={s} now={data.generated_at} />
              </td>
              <td className={`${TD} ${STATUS_PAD}`}>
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

/**
 * AdminCompanies.dc.html line 47, the "Job boards" card: h2 (18 / 700), the muted line, then every source of the settings
 * (the maintainer-approved difference: the render's placeholder names only the boards) with its switch, last run, Re-run
 * and the failures behind its chip. The rule of the re-run wait goes under the card.
 */
function JobBoardsList({ locale, data, flow, change, onFailures }: RowProps): ReactElement {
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
            {t(locale, "admin", "boards.heading")}
          </h2>
          <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "boards.intro")}</p>
          <SourcesTable locale={locale} data={data} flow={flow} change={change} onFailures={onFailures} />
        </div>
      </div>
      <p className="m-0 text-[13px] leading-[1.6] text-muted">{note}</p>
    </>
  );
}

/**
 * The Job boards card, with the Re-run dialog and the failures dialog of the v1-21 / v1-25 Sources tab it replaces. The
 * page is a convenience, never the guard: the API answers a user session and every personal token with 403, and a 403
 * here shows the not-found page.
 */
export function JobBoardsCard({ locale }: { readonly locale: Locale }): ReactElement {
  const sources = useAdminSources(true);
  const flow = useRerunFlow(locale, sources.data);
  const change = useSourceSwitch(locale);
  const failures = useFailuresDialog();
  const shown = sources.data ? flow.withStarted(sources.data) : undefined;
  if (sources.error instanceof ApiError && sources.error.status === 403) notFound();
  if (!shown) {
    return sources.isError ? (
      <LoadError
        locale={locale}
        heading={t(locale, "admin", "sources.loadError.heading")}
        retry={() => void sources.refetch()}
      />
    ) : (
      <p role="status" className="m-0 text-[14px] text-muted">
        {t(locale, "admin", "sources.loading")}
      </p>
    );
  }
  return (
    <>
      <JobBoardsList locale={locale} data={shown} flow={flow} change={change} onFailures={failures.open} />
      <RerunDialog locale={locale} flow={flow} cooldownHours={shown.cooldown_hours} />
      <SourceFailuresDialog locale={locale} dialog={failures} />
    </>
  );
}
