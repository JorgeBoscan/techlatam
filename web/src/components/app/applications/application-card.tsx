import type { ReactElement } from "react";

import { JobCard } from "@/components/app/job/job-card";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { ApplicationStatusMenu } from "./application-status-menu";
import type { ApplicationStatus } from "./status";

type Job = components["schemas"]["Job"];

/**
 * One application, everywhere it appears (board column or list group):
 * WP15's `JobCard` ("any later screen that needs a job card... should
 * import this one rather than build a second" — that file's own
 * comment) plus this page's one addition, the status move menu
 * (T082 step 2). Composed as a sibling, not folded into `JobCard`
 * itself, so WP15's approved card stays untouched and the source-
 * disclosure guarantee it already carries (`job.source` is a required
 * prop) keeps holding here unchanged.
 */
export function ApplicationCard({
  job,
  status,
  locale,
}: {
  readonly job: Job;
  readonly status: ApplicationStatus;
  readonly locale: Locale;
}): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <JobCard job={job} locale={locale} />
      <ApplicationStatusMenu job={job} status={status} locale={locale} />
    </div>
  );
}
