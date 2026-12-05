"use client";

import type { ReactElement } from "react";
import { useEffect, useRef, useState } from "react";

import { JobDiscardDialog } from "@/components/app/job/discard-dialog";
import { DISCARD_REASONS } from "@/components/app/job/discard-reasons";
import { useJobStatus } from "@/components/app/job/use-job-status";
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { CHIP_CLASSES, ChipChevron } from "./application-chip";
import { consumePendingFocus, markPendingFocus } from "./focus-after-move";
import { APPLICATION_STATUS_ORDER, type ApplicationStatus } from "./status";

type Job = components["schemas"]["Job"];

/** Applications.dc.html's chip: "Discarded: salary" for a known reason key; an unknown or free-text one reads "Discarded". */
function chipLabel(locale: Locale, job: Job, status: ApplicationStatus): string {
  const reason = DISCARD_REASONS.find((key) => key === job.discard_reason);
  if (status !== "discarded" || !reason) return t(locale, "job", `status.${status}`);
  return t(locale, "job", "status.discardedWithReason", { reason: t(locale, "job", `discardReason.${reason}`) });
}

/**
 * The board/list card's own move control (T082 step 2), drawn as the design's `chip` pill with a chevron (the
 * design draws the status as a label; no render shows a move control, so this is built from the same chip): a dropdown
 * listing the four OTHER statuses, built on Radix's `DropdownMenu` (the
 * same primitive the account/locale/theme menus use) so arrow-key
 * navigation, type-ahead and Escape-to-close all come for free — this
 * is the whole interaction (R8: a menu, never drag-and-drop).
 *
 * Selecting "discarded" routes through the same discard confirmation
 * `job-status-select.tsx` (the detail view's control) already uses,
 * for the same reason: dismissal is the one destructive-feeling
 * transition in the set.
 */
export function ApplicationStatusMenu({
  job,
  status,
  locale,
}: {
  readonly job: Job;
  readonly status: ApplicationStatus;
  readonly locale: Locale;
}): ReactElement {
  const { setStatus, isPending, isError } = useJobStatus(job.id);
  const [discardOpen, setDiscardOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const triggerId = `application-status-trigger-${job.id}`;

  // See `focus-after-move.ts`: once this card re-mounts in its NEW
  // column (a different DOM subtree — React cannot keep the old node
  // across that), this runs and claims focus if this is the card a move
  // was just made from.
  useEffect(() => {
    if (consumePendingFocus(job.id)) {
      triggerRef.current?.focus();
    }
  }, [job.id]);

  function moveTo(next: ApplicationStatus): void {
    if (next === "discarded") {
      setDiscardOpen(true);
      return;
    }
    markPendingFocus(job.id);
    setStatus(next);
  }

  const otherStatuses = APPLICATION_STATUS_ORDER.filter((candidate) => candidate !== status);
  const statusLabel = chipLabel(locale, job, status);

  return (
    <>
      <DropdownMenuRoot>
        <DropdownMenuTrigger
          ref={triggerRef}
          id={triggerId}
          disabled={isPending}
          aria-label={t(locale, "applications", "card.statusMenuLabel", {
            status: statusLabel,
            title: job.title,
            company: job.company,
          })}
          className="-my-[9px] inline-flex min-h-11 cursor-pointer items-center rounded-full focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-accent-text disabled:cursor-default disabled:opacity-60"
        >
          <span className={CHIP_CLASSES}>
            {statusLabel}
            <ChipChevron />
          </span>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          {otherStatuses.map((candidate) => (
            <DropdownMenuItem
              key={candidate}
              onSelect={() => {
                moveTo(candidate);
              }}
            >
              {t(locale, "applications", "card.moveTo", { status: t(locale, "job", `status.${candidate}`) })}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenuRoot>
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
        onConfirm={(reason) => {
          markPendingFocus(job.id);
          setStatus("discarded", reason);
        }}
      />
    </>
  );
}
