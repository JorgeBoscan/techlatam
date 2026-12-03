"use client";

import type { ChangeEvent, ReactElement } from "react";
import { useState } from "react";

import { APPLICATION_STATUS_ORDER, type ApplicationStatus } from "@/components/app/applications/status";
import { Field } from "@/components/ui/field";
import { Select } from "@/components/ui/select";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobDiscardDialog } from "./discard-dialog";
import { useJobStatus } from "./use-job-status";

type Job = components["schemas"]["Job"];

/**
 * The detail view's full status control (T080): all five statuses, one
 * native `<select>`. Selecting "closed" routes through the same
 * discard confirmation the card uses (`JobDiscardDialog`) rather than
 * committing immediately — dismissal is the one destructive-feeling
 * transition in the set (`DiscardDialog.dc.html`).
 */
export function JobStatusSelect({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  const { status, setStatus, isPending, isError } = useJobStatus(job.id);
  const [discardOpen, setDiscardOpen] = useState(false);

  function handleChange(event: ChangeEvent<HTMLSelectElement>): void {
    const next = event.target.value as ApplicationStatus;
    if (next === "closed") {
      setDiscardOpen(true);
      return;
    }
    setStatus(next);
  }

  return (
    <div className="flex flex-col gap-2">
      <Field label={t(locale, "job", "detail.statusLabel")}>
        <Select value={status ?? ""} disabled={isPending} onChange={handleChange}>
          <option value="" disabled>
            {t(locale, "job", "detail.statusLabel")}
          </option>
          {APPLICATION_STATUS_ORDER.map((option) => (
            <option key={option} value={option}>
              {t(locale, "job", `status.${option}`)}
            </option>
          ))}
        </Select>
      </Field>
      {isError && (
        <p role="alert" className="text-sm text-danger">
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
