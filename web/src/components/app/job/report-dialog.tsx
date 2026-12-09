"use client";

import type { ReactElement, SyntheticEvent } from "react";
import { useState } from "react";

import {
  DialogClose,
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type ReportProblem, useReportJob } from "@/lib/queries/reports";

import { DIALOG_BUTTON } from "./discard-dialog";
import { buttonClass } from "./job-detail-parts";

/** The render's seven problems, in its order (ReportDialog.dc.html `rp0`..`rp6`); the keys are the contract's. */
const PROBLEMS: readonly ReportProblem[] = ["location", "salary", "seniority", "role", "closed", "duplicate", "other"];

/** The API's error code for a second report of the same job by the same user. */
const ALREADY_REPORTED = "already_reported";

/** The message for a failed send: the daily cap, no profile yet, a job that is gone, or anything else. */
function errorKey(error: Error): "limit" | "profile" | "notFound" | "generic" {
  if (!(error instanceof ApiError)) return "generic";
  if (error.status === 429) return "limit";
  if (error.status === 409 && error.code !== ALREADY_REPORTED) return "profile";
  if (error.status === 404) return "notFound";
  return "generic";
}

/**
 * The seven problems as a radio group, none chosen to begin with (ReportDialog.dc.html `fieldset`). The render keeps the
 * browser's own radio margin (4 px left, 3 px right), which the reset removes, so it is set here.
 */
function ProblemChoices({
  locale,
  problem,
  onChange,
}: {
  readonly locale: Locale;
  readonly problem: ReportProblem | undefined;
  readonly onChange: (problem: ReportProblem) => void;
}): ReactElement {
  return (
    <fieldset className="m-0 border-none p-0">
      <legend className="sr-only">{t(locale, "job", "report.problemLegend")}</legend>
      {PROBLEMS.map((key) => (
        <label
          key={key}
          className="flex min-h-11 cursor-pointer min-[641px]:min-h-9 items-center gap-2 text-sm text-text"
        >
          <input
            type="radio"
            name="report-problem"
            value={key}
            checked={problem === key}
            onChange={() => {
              onChange(key);
            }}
            className="mr-[3px] ml-1 size-[18px] flex-none cursor-pointer accent-accent"
          />
          {t(locale, "job", `report.problem.${key}`)}
        </label>
      ))}
    </fieldset>
  );
}

/** The dialog's form. It lives inside the dialog's content, so it starts empty each time the dialog opens. */
function ReportForm({
  jobId,
  locale,
  onFiled,
  onAlreadyReported,
}: {
  readonly jobId: string;
  readonly locale: Locale;
  readonly onFiled: (hidden: boolean) => void;
  /** The server already has a report from this person on this job (409 `already_reported`). */
  readonly onAlreadyReported: () => void;
}): ReactElement {
  const [problem, setProblem] = useState<ReportProblem | undefined>(undefined);
  const report = useReportJob(jobId);

  function submit(event: SyntheticEvent): void {
    event.preventDefault();
    if (!problem) return;
    report.mutate(
      { problem },
      {
        onSuccess: (filed) => {
          onFiled(filed.hidden);
        },
        onError: (error) => {
          if (error instanceof ApiError && error.code === ALREADY_REPORTED) onAlreadyReported();
        },
      },
    );
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-[18px]">
      <ProblemChoices locale={locale} problem={problem} onChange={setProblem} />
      <p className="m-0 text-xs leading-[1.6] text-muted">{t(locale, "job", "report.note")}</p>
      {report.error && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "job", `report.error.${errorKey(report.error)}`)}
        </p>
      )}
      <DialogFooter>
        <DialogClose type="button" className={`${DIALOG_BUTTON} border-border bg-surface text-text`}>
          {t(locale, "job", "report.cancel")}
        </DialogClose>
        <button
          type="submit"
          disabled={!problem || report.isPending}
          className={`${DIALOG_BUTTON} border-accent bg-accent text-on-accent disabled:cursor-default disabled:opacity-60`}
        >
          {t(locale, "job", "report.send")}
        </button>
      </DialogFooter>
    </form>
  );
}

/**
 * "Something wrong?" and the Report dialog (F14; `JobDetail.dc.html` and `ReportDialog.dc.html`). The dialog is the
 * discard dialog's primitive, so focus is trapped, Escape and the scrim close it and focus returns to the button.
 * A report that hides the job sends the person back to Today (the job is no longer in their lists); any other report
 * closes the dialog. One report per person per job: once reported (`reportedAt` from the job, or a report sent just
 * now, or a 409 `already_reported`), the row says "You reported this job on [date]" and the button is disabled.
 */
export function ReportJob({
  jobId,
  locale,
  reportedAt,
  goToList = () => {
    window.location.assign(`${localePath(locale)}/today`);
  },
}: {
  readonly jobId: string;
  readonly locale: Locale;
  /** When this person reported the job (`Job.reported_at`), undefined when they have not. */
  readonly reportedAt?: string | undefined;
  /** Where a report that hides the job takes the person. Today's list by default. */
  readonly goToList?: () => void;
}): ReactElement {
  const [open, setOpen] = useState(false);
  // Set by a report sent from this page, before the job is read again: a date, or "" when only a 409 told us.
  const [localAt, setLocalAt] = useState<string | undefined>(undefined);
  const at = reportedAt ?? localAt;

  function filed(hidden: boolean): void {
    setOpen(false);
    if (hidden) goToList();
    else setLocalAt(new Date().toISOString());
  }

  function alreadyReported(): void {
    setOpen(false);
    setLocalAt("");
  }

  return (
    <div className="flex flex-wrap items-center gap-3 text-sm">
      <span className="text-muted">{t(locale, "job", "report.prompt")}</span>
      <DialogRoot open={open} onOpenChange={setOpen}>
        <DialogTrigger disabled={at !== undefined} className={buttonClass("small", "secondary")}>
          {t(locale, "job", "report.button")}
        </DialogTrigger>
        <DialogContent maxWidth={480}>
          <DialogHeader>
            <DialogTitle>{t(locale, "job", "report.title")}</DialogTitle>
            <DialogCloseButton label={t(locale, "job", "report.close")} />
          </DialogHeader>
          <DialogDescription className="text-[14px]!">{t(locale, "job", "report.intro")}</DialogDescription>
          <ReportForm jobId={jobId} locale={locale} onFiled={filed} onAlreadyReported={alreadyReported} />
        </DialogContent>
      </DialogRoot>
      <span className="text-muted">{t(locale, "job", "report.hint")}</span>
      {at !== undefined && (
        <p role="status" className="m-0 w-full text-sm text-accent-text">
          {at
            ? t(locale, "job", "report.reported", {
                date: formatDate(locale, new Date(at), { dateStyle: "medium", timeZone: "UTC" }),
              })
            : t(locale, "job", "report.alreadyReported")}
        </p>
      )}
    </div>
  );
}
