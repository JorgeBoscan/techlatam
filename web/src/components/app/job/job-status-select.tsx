"use client";

import type { ChangeEvent, ReactElement } from "react";
import { useId, useState } from "react";

import { APPLICATION_STATUS_ORDER, type ApplicationStatus } from "@/components/app/applications/status";
import { Select } from "@/components/ui/select";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobDiscardDialog } from "./discard-dialog";
import { useJobStatus } from "./use-job-status";

type Job = components["schemas"]["Job"];

/**
 * The detail view's Status control (`JobDetail.dc.html` `select#status`): a 13 / 600 label and a native `<select>`,
 * inline, drawn as a fragment so the header's flex row lays it out beside "Open posting". Selecting "closed" routes
 * through the Discard dialog (`DiscardDialog.dc.html`) rather than committing, the one destructive-feeling transition.
 *
 * The render has seven options (New, Saved, Applied, Interview, Offer, Rejected, Discarded). The contract has the five
 * statuses of `ApplicationStatus` and "no status" (shown as "New"): there is no value for "Rejected" apart from
 * "Discarded" (both are `closed`) and none to go back to "New", so "New" is offered only while the job has no status.
 * Reported as a backend gap in the checklist.
 */
export function JobStatusSelect({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  const { status, setStatus, isPending, isError } = useJobStatus(job.id);
  const [discardOpen, setDiscardOpen] = useState(false);
  const id = useId();

  function handleChange(event: ChangeEvent<HTMLSelectElement>): void {
    if (isPending) return;
    const next = event.target.value as ApplicationStatus;
    if (next === "closed") {
      setDiscardOpen(true);
      return;
    }
    setStatus(next);
  }

  return (
    <>
      <label htmlFor={id} className="text-[13px] font-semibold text-text">
        {t(locale, "job", "detail.statusLabel")}
      </label>
      {/* aria-disabled, not disabled: a disabled select can't take the focus the Discard dialog hands back while the
          request is still in flight; changes are ignored instead (handleChange). */}
      <Select id={id} value={status ?? ""} aria-disabled={isPending || undefined} onChange={handleChange}>
        <option value="" disabled={status !== undefined}>
          {t(locale, "job", "detail.statusNew")}
        </option>
        {APPLICATION_STATUS_ORDER.map((option) => (
          <option key={option} value={option}>
            {t(locale, "job", `status.${option}`)}
          </option>
        ))}
      </Select>
      {isError && (
        <p role="alert" className="w-full text-sm text-danger">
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
          // The dialog has no trigger, so focus would fall to <body>; hand it back to the control that opened it.
          event.preventDefault();
          document.getElementById(id)?.focus();
        }}
        onConfirm={() => {
          setStatus("closed");
        }}
      />
    </>
  );
}
