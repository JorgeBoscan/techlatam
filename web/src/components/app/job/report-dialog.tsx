"use client";

import type { ReactElement, SyntheticEvent } from "react";
import { useId, useState } from "react";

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
import { type Locale, localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type ReportProblem, useReportJob } from "@/lib/queries/reports";

import { DIALOG_BUTTON } from "./discard-dialog";
import { buttonClass } from "./job-detail-parts";

/** The render's seven problems, in its order (ReportDialog.dc.html `rp0`..`rp6`); the keys are the contract's. */
const PROBLEMS: readonly ReportProblem[] = ["location", "salary", "seniority", "role", "closed", "duplicate", "other"];
/** The contract's limit on the optional details (`JobReportCreate.note`). */
const NOTE_MAX = 500;
const FOCUS = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";

/** The message for a failed send: the daily cap, no profile yet, a job that is gone, or anything else. */
function errorKey(error: Error): "limit" | "profile" | "notFound" | "generic" {
  if (!(error instanceof ApiError)) return "generic";
  if (error.status === 429) return "limit";
  if (error.status === 409) return "profile";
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
}: {
  readonly jobId: string;
  readonly locale: Locale;
  readonly onFiled: (hidden: boolean) => void;
}): ReactElement {
  const [problem, setProblem] = useState<ReportProblem | undefined>(undefined);
  const [note, setNote] = useState("");
  const noteId = useId();
  const report = useReportJob(jobId);

  function submit(event: SyntheticEvent): void {
    event.preventDefault();
    if (!problem) return;
    const details = note.trim();
    report.mutate(
      { problem, ...(details ? { note: details } : {}) },
      {
        onSuccess: (filed) => {
          onFiled(filed.hidden);
        },
      },
    );
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-[18px]">
      <ProblemChoices locale={locale} problem={problem} onChange={setProblem} />
      <div className="flex flex-col gap-1.5">
        <label htmlFor={noteId} className="text-[13px] font-semibold text-text">
          {t(locale, "job", "report.detailsLabel")}
        </label>
        <textarea
          id={noteId}
          rows={3}
          maxLength={NOTE_MAX}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
          }}
          className={`box-border w-full rounded-lg border border-border bg-surface p-2.5 text-sm leading-[normal] text-text ${FOCUS}`}
        />
      </div>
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
 * closes the dialog and says it was sent.
 */
export function ReportJob({
  jobId,
  locale,
  goToList = () => {
    window.location.assign(`${localePath(locale)}/today`);
  },
}: {
  readonly jobId: string;
  readonly locale: Locale;
  /** Where a report that hides the job takes the person. Today's list by default. */
  readonly goToList?: () => void;
}): ReactElement {
  const [open, setOpen] = useState(false);
  const [sent, setSent] = useState(false);

  function filed(hidden: boolean): void {
    setOpen(false);
    if (hidden) goToList();
    else setSent(true);
  }

  return (
    <div className="flex flex-wrap items-center gap-3 text-sm">
      <span className="text-muted">{t(locale, "job", "report.prompt")}</span>
      <DialogRoot open={open} onOpenChange={setOpen}>
        <DialogTrigger className={buttonClass("small", "secondary")}>{t(locale, "job", "report.button")}</DialogTrigger>
        <DialogContent maxWidth={480}>
          <DialogHeader>
            <DialogTitle>{t(locale, "job", "report.title")}</DialogTitle>
            <DialogCloseButton label={t(locale, "job", "report.close")} />
          </DialogHeader>
          <DialogDescription className="text-[14px]!">{t(locale, "job", "report.intro")}</DialogDescription>
          <ReportForm jobId={jobId} locale={locale} onFiled={filed} />
        </DialogContent>
      </DialogRoot>
      <span className="text-muted">{t(locale, "job", "report.hint")}</span>
      {sent && (
        <p role="status" className="m-0 w-full text-sm text-accent-text">
          {t(locale, "job", "report.sent")}
        </p>
      )}
    </div>
  );
}
