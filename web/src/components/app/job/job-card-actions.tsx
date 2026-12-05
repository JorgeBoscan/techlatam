"use client";

import type { ReactElement, RefObject } from "react";
import { useRef, useState } from "react";

import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobDiscardDialog } from "./discard-dialog";
import { useJobStatus } from "./use-job-status";

type Job = components["schemas"]["Job"];

// Today.dc.html draws these 40 px high; every button is built at 44 (maintainer, 2026-12-04).
const BUTTON =
  "inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-lg border px-3.5 py-[9px] text-sm font-semibold whitespace-nowrap";
const SECONDARY = "border-border bg-surface text-text";
const ICON_BUTTON =
  "inline-flex size-11 flex-none cursor-pointer items-center justify-center rounded-[10px] border border-border bg-surface text-muted";

interface CardActions {
  readonly isSaved: boolean;
  readonly isPending: boolean;
  readonly saveLabel: string;
  readonly save: () => void;
  readonly discard: () => void;
  /** The Discard button: the dialog has no trigger, so closing it hands focus back here (see JobCardActions). */
  readonly discardRef: RefObject<HTMLButtonElement | null>;
}

function BookmarkIcon({ filled }: { readonly filled: boolean }): ReactElement {
  return (
    <svg
      aria-hidden="true"
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill={filled ? "currentColor" : "none"}
      stroke="currentColor"
      strokeWidth={2}
      strokeLinejoin="round"
    >
      <path d="M6 3h12v18l-6-4-6 4z" />
    </svg>
  );
}

function CrossIcon(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2.2}
      strokeLinecap="round"
    >
      <path d="M6 6l12 12M18 6L6 18" />
    </svg>
  );
}

/** Desktop: Open posting (primary), Save and Discard… in a column. */
function DesktopActions({
  job,
  locale,
  actions,
}: {
  readonly job: Job;
  readonly locale: Locale;
  readonly actions: CardActions;
}): ReactElement {
  return (
    <>
      <a
        href={job.source.url}
        target="_blank"
        rel="noopener noreferrer"
        aria-label={t(locale, "today", "card.openPostingFor", { title: job.title, company: job.company })}
        className={cn(BUTTON, "border-accent bg-accent text-on-accent")}
      >
        {t(locale, "job", "card.openPosting")}
      </a>
      <button
        type="button"
        disabled={actions.isPending || actions.isSaved}
        aria-label={actions.saveLabel}
        onClick={actions.save}
        className={cn(BUTTON, SECONDARY)}
      >
        {t(locale, "job", actions.isSaved ? "status.saved" : "card.save")}
      </button>
      <button
        type="button"
        disabled={actions.isPending}
        aria-label={t(locale, "job", "card.dismissFor", { title: job.title, company: job.company })}
        onClick={actions.discard}
        ref={actions.discardRef}
        className={cn(BUTTON, SECONDARY)}
      >
        {t(locale, "job", "card.dismiss")}
      </button>
    </>
  );
}

/** Phone: Save and Discard as icon buttons; no Open posting (the title opens the job). */
function PhoneActions({
  job,
  locale,
  actions,
}: {
  readonly job: Job;
  readonly locale: Locale;
  readonly actions: CardActions;
}): ReactElement {
  return (
    <>
      <button
        type="button"
        disabled={actions.isPending || actions.isSaved}
        aria-label={actions.saveLabel}
        onClick={actions.save}
        className={cn(ICON_BUTTON, actions.isSaved && "text-accent-text")}
      >
        <BookmarkIcon filled={actions.isSaved} />
      </button>
      <button
        type="button"
        disabled={actions.isPending}
        aria-label={t(locale, "job", "card.dismissFor", { title: job.title, company: job.company })}
        onClick={actions.discard}
        ref={actions.discardRef}
        className={ICON_BUTTON}
      >
        <CrossIcon />
      </button>
    </>
  );
}

/**
 * The card's actions (desktop and phone sets above). Discard opens the confirmation dialog (`DiscardDialog.dc.html`);
 * Save moves the job to the saved status (`useJobStatus`).
 */
export function JobCardActions({
  job,
  locale,
  phone = false,
}: {
  readonly job: Job;
  readonly locale: Locale;
  readonly phone?: boolean;
}): ReactElement {
  const { status, setStatus, isPending, isError } = useJobStatus(job.id);
  const [discardOpen, setDiscardOpen] = useState(false);
  const discardRef = useRef<HTMLButtonElement>(null);
  const isSaved = status === "saved";
  const actions: CardActions = {
    isSaved,
    isPending,
    saveLabel: t(locale, isSaved ? "today" : "job", isSaved ? "card.savedFor" : "card.saveFor", {
      title: job.title,
      company: job.company,
    }),
    save: () => {
      setStatus("saved");
    },
    discard: () => {
      setDiscardOpen(true);
    },
    discardRef,
  };
  const ActionSet = phone ? PhoneActions : DesktopActions;

  return (
    <div className={cn("flex", phone ? "gap-2" : "flex-[1_1_140px] flex-col gap-2")}>
      <ActionSet job={job} locale={locale} actions={actions} />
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
        onCloseAutoFocus={(event) => {
          // Controlled with no DialogTrigger, so Radix has nothing to return focus to: hand it back to Discard. After
          // a confirmed discard that button is disabled for the request and cannot take it; focus then stays put.
          event.preventDefault();
          discardRef.current?.focus();
        }}
        onConfirm={(reason) => {
          setStatus("discarded", reason);
        }}
      />
    </div>
  );
}
