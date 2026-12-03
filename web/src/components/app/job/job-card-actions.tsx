"use client";

import type { ReactElement } from "react";
import { useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobDiscardDialog } from "./discard-dialog";
import { useJobStatus } from "./use-job-status";

type Job = components["schemas"]["Job"];

const BUTTON_CLASS = "min-h-11 rounded-[8px] border border-border bg-surface px-4 text-sm font-semibold text-text";
const PRIMARY_BUTTON_CLASS =
  "min-h-11 rounded-[8px] border border-accent bg-accent px-4 text-sm font-semibold text-inverse-text";

/**
 * The card's small action set (T077/T080): open the posting, save, or
 * discard. The detail view has its own, fuller action set
 * (`job-status-select.tsx`) — this is deliberately not shared with it,
 * because the card's "save/dismiss" pair and the detail view's full
 * five-status control are different interactions over the same
 * `useJobStatus` (one mutation, two UIs).
 */
export function JobCardActions({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  const { status, setStatus, isPending, isError } = useJobStatus(job.id);
  const [discardOpen, setDiscardOpen] = useState(false);
  const isSaved = status === "saved";

  return (
    <div className="flex flex-none flex-col gap-2">
      <a
        href={job.source.url}
        target="_blank"
        rel="noopener noreferrer"
        aria-label={t(locale, "job", "card.openPostingFor", { title: job.title, company: job.company })}
        className={`${PRIMARY_BUTTON_CLASS} inline-flex items-center justify-center text-center`}
      >
        {t(locale, "job", "card.openPosting")}
      </a>
      <button
        type="button"
        disabled={isPending || isSaved}
        aria-label={
          isSaved
            ? t(locale, "job", "card.savedFor", { title: job.title, company: job.company })
            : t(locale, "job", "card.saveFor", { title: job.title, company: job.company })
        }
        onClick={() => {
          setStatus("saved");
        }}
        className={BUTTON_CLASS}
      >
        {isSaved ? t(locale, "job", "status.saved") : t(locale, "job", "card.save")}
      </button>
      <button
        type="button"
        disabled={isPending}
        aria-label={t(locale, "job", "card.dismissFor", { title: job.title, company: job.company })}
        onClick={() => {
          setDiscardOpen(true);
        }}
        className={BUTTON_CLASS}
      >
        {t(locale, "job", "card.dismiss")}
      </button>
      {isError && (
        <p role="alert" className="text-xs text-danger">
          {t(locale, "job", "card.statusError")}
        </p>
      )}
      <JobDiscardDialog
        open={discardOpen}
        onOpenChange={setDiscardOpen}
        title={job.title}
        company={job.company}
        locale={locale}
        onConfirm={() => {
          setStatus("closed");
        }}
      />
    </div>
  );
}
