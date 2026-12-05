"use client";

import type { ReactElement } from "react";

import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobDetailDesktop } from "./job-detail-desktop";
import { JobDetailPhone } from "./job-detail-phone";
import { useIsPhoneViewport } from "./use-is-phone-viewport";

type Job = components["schemas"]["Job"];

/**
 * The loaded job detail (T078), built from `docs/design/pages/JobDetail.dc.html`. The render draws two layouts, a
 * desktop one and a phone one (switch at 640 px); exactly one is mounted. Nothing is drawn until the width is known,
 * which happens before the first paint (`useIsPhoneViewport`).
 *
 * No apply-on-behalf action anywhere on this page: "Open posting" is a link to `job.source.url`, the only outbound
 * action (F13 is out of scope; auto-apply is a charter prohibition).
 */
export function JobDetailContent({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement | null {
  const isPhone = useIsPhoneViewport();
  if (isPhone === undefined) return null;
  return isPhone ? <JobDetailPhone job={job} locale={locale} /> : <JobDetailDesktop job={job} locale={locale} />;
}
