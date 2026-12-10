import type { ReactElement } from "react";

import { useJob } from "@/lib/queries/jobs";
import type { components } from "@/types/api";

type Job = components["schemas"]["Job"];

/**
 * For component tests: hands `children` the job as the API returns it now. The status controls read `job.status`, so a
 * test that sets a status needs the job to refetch, as the real list and detail pages do after the change. Not part
 * of the app; never imported outside tests.
 */
export function LiveJob({
  job,
  children,
}: {
  readonly job: Job;
  readonly children: (job: Job) => ReactElement;
}): ReactElement {
  const live = useJob(job.id);
  return children(live.data ?? job);
}
