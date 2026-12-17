"use client";

import { type ReactElement, useState } from "react";

import { DIALOG_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import {
  DialogClose,
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
} from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { type AdminSourceFailures, useAdminSourceFailures } from "@/lib/queries/admin";

import { sourceName, TD, TH } from "./admin-table";

type Failure = AdminSourceFailures["failures"][number];

/** The source whose failures the dialog shows, and the chip focus goes back to when it closes. */
interface FailuresTarget {
  readonly source: string;
  readonly trigger: HTMLElement | null;
  /** The table the chip sits in: it outlives a re-render of the row, so focus can land there if the chip did not. */
  readonly fallback: HTMLElement | null;
}

export interface FailuresDialog {
  readonly target: FailuresTarget | undefined;
  readonly open: (source: string, trigger: HTMLElement | null) => void;
  readonly close: () => void;
}

/** The state of the failure dialog of a page: which source it is open for. */
export function useFailuresDialog(): FailuresDialog {
  const [target, setTarget] = useState<FailuresTarget | undefined>(undefined);
  return {
    target,
    open: (source, trigger) => {
      setTarget({ source, trigger, fallback: trigger?.closest("table") ?? null });
    },
    close: () => {
      setTarget(undefined);
    },
  };
}

const KIND_KEYS = {
  bot_challenge: "failures.kind.botChallenge",
  cap: "failures.kind.cap",
  timeout: "failures.kind.timeout",
  bad_shape: "failures.kind.badShape",
  other: "failures.kind.other",
} as const;

const HTTP_REASONS = new Map([
  [401, "failures.http.401"],
  [403, "failures.http.403"],
  [404, "failures.http.404"],
  [410, "failures.http.410"],
  [429, "failures.http.429"],
] as const);

/** The error as a person reads it: a fixed word per kind, and "{status} {reason}" for an HTTP status. */
export function errorLabel(locale: Locale, failure: Pick<Failure, "kind" | "status">): string {
  if (failure.kind !== "http_status") return t(locale, "admin", KIND_KEYS[failure.kind]);
  const status = failure.status ?? 0;
  const key = HTTP_REASONS.get(status as 401) ?? (status >= 500 && status <= 599 ? "failures.http.5xx" : undefined);
  return key
    ? t(locale, "admin", "failures.httpLine", { status, reason: t(locale, "admin", key) })
    : t(locale, "admin", "failures.httpOther", { status });
}

const TIME: Intl.DateTimeFormatOptions = { timeStyle: "short" };
const WHEN: Intl.DateTimeFormatOptions = { dateStyle: "medium", timeStyle: "short" };

function FailuresTable({
  locale,
  data,
}: {
  readonly locale: Locale;
  readonly data: AdminSourceFailures;
}): ReactElement {
  return (
    <>
      <div className="max-h-[50vh] overflow-auto">
        <table className="w-full border-collapse" aria-label={t(locale, "admin", "failures.tableLabel")}>
          <thead>
            <tr className="text-left text-[13px] text-muted">
              <th scope="col" className={TH}>
                {t(locale, "admin", "failures.target")}
              </th>
              <th scope="col" className={TH}>
                {t(locale, "admin", "failures.error")}
              </th>
              <th scope="col" className={TH}>
                {t(locale, "admin", "failures.time")}
              </th>
            </tr>
          </thead>
          <tbody>
            {data.failures.map((f, i) => (
              // The list has no id and a target can repeat (a board's pages): position is its identity.
              <tr key={`${f.target}-${String(i)}`}>
                <td className={`${TD} [overflow-wrap:anywhere]`}>{f.target}</td>
                <td className={TD}>{errorLabel(locale, f)}</td>
                <td className={`${TD} whitespace-nowrap`}>{formatDate(locale, new Date(f.at), TIME)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {data.more > 0 ? (
        <p className="m-0 text-[13px] text-muted">{t(locale, "admin", "failures.more", { count: data.more })}</p>
      ) : null}
    </>
  );
}

/** What the run lost besides failed targets: only the counts above zero, so an empty list still says why it is not OK. */
function LostWork({
  locale,
  data,
}: {
  readonly locale: Locale;
  readonly data: AdminSourceFailures;
}): ReactElement | null {
  const lines = [
    ["failures.unsaved", data.unsaved],
    ["failures.notStarted", data.not_started],
    ["failures.crashed", data.crashed],
  ] as const;
  const shown = lines.filter(([, count]) => count > 0);
  if (shown.length === 0) return null;
  return (
    <ul className="m-0 list-none p-0 text-[14px] leading-[1.6] text-muted">
      {shown.map(([key, count]) => (
        <li key={key}>{t(locale, "admin", key, { count })}</li>
      ))}
    </ul>
  );
}

function Body({
  locale,
  state,
}: {
  readonly locale: Locale;
  readonly state: ReturnType<typeof useAdminSourceFailures>;
}): ReactElement {
  const data = state.data;
  if (state.isError) {
    return (
      <p role="alert" className="m-0 text-[14px] leading-[1.6] text-danger">
        {t(locale, "admin", "failures.loadError")}
      </p>
    );
  }
  if (!data) {
    return (
      <p role="status" className="m-0 text-[14px] text-muted">
        {t(locale, "admin", "failures.loading")}
      </p>
    );
  }
  if (!data.recorded) {
    return <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "failures.notRecorded")}</p>;
  }
  const lost = <LostWork locale={locale} data={data} />;
  if (data.failures.length === 0) {
    const lostWork = data.unsaved + data.not_started + data.crashed > 0;
    return lostWork ? (
      lost
    ) : (
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "failures.empty")}</p>
    );
  }
  return (
    <>
      <FailuresTable locale={locale} data={data} />
      {lost}
    </>
  );
}

/**
 * The failures of a source's latest run, behind its Partial or Failed chip (Overview card and Sources tab). No render
 * shows it: it is the Re-run confirm dialog's frame (title with the 44 px close button, body, footer Close) around a
 * table with the Overview's own `TH` / `TD` cells, read-only. Targets are third-party text: shown as text only. Focus goes
 * back to the chip; Escape and both close buttons close it.
 */
export function SourceFailuresDialog({
  locale,
  dialog,
}: {
  readonly locale: Locale;
  readonly dialog: FailuresDialog;
}): ReactElement | null {
  const { target } = dialog;
  const state = useAdminSourceFailures(target?.source);
  if (!target) return null;
  const subtitle = state.data?.run_started_at
    ? t(locale, "admin", "failures.subtitle", { time: formatDate(locale, new Date(state.data.run_started_at), WHEN) })
    : t(locale, "admin", "failures.subtitleNone");
  return (
    <DialogRoot
      open
      onOpenChange={(open) => {
        if (!open) dialog.close();
      }}
    >
      <DialogContent
        maxWidth={720}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          const { trigger, fallback } = target;
          if (trigger?.isConnected) {
            trigger.focus();
          } else if (fallback?.isConnected) {
            // The polled list drew the chip again (its status changed): a table is not focusable until it has a tabindex.
            fallback.tabIndex = -1;
            fallback.focus();
          }
        }}
      >
        <DialogHeader>
          <DialogTitle className="min-w-0 [overflow-wrap:break-word]">
            {t(locale, "admin", "failures.title", { source: sourceName(target.source) })}
          </DialogTitle>
          <DialogCloseButton label={t(locale, "admin", "failures.close")} />
        </DialogHeader>
        <DialogDescription className="text-[14px]!">{state.data ? subtitle : " "}</DialogDescription>
        <Body locale={locale} state={state} />
        <DialogFooter>
          <DialogClose type="button" className={DIALOG_SECONDARY_BUTTON}>
            {t(locale, "admin", "failures.close")}
          </DialogClose>
        </DialogFooter>
      </DialogContent>
    </DialogRoot>
  );
}
