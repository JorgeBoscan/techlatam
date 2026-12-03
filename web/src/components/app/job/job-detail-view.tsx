"use client";

import type { ReactElement } from "react";
import { useEffect } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { useJob } from "@/lib/queries/jobs";

import { JobDetailContent } from "./job-detail-content";
import { JobDetailMessage } from "./job-detail-message";

interface MessageProps {
  heading: string;
  body: string;
  onRetry?: () => void;
}

/** "Not found" and "invalid id" are the same visual message with a different body (T078's 404 and malformed-id edge cases). */
function notFoundMessage(locale: Locale, bodyKey: "detail.invalidId" | "detail.notFoundBody"): MessageProps {
  return { heading: t(locale, "job", "detail.notFoundHeading"), body: t(locale, "job", bodyKey) };
}

/** Any failure that isn't a 404 gets a retry; a 404 gets the same message `notFoundMessage` renders everywhere else. */
function errorMessage(locale: Locale, isNotFound: boolean, onRetry: () => void): MessageProps {
  if (isNotFound) return notFoundMessage(locale, "detail.notFoundBody");
  return { heading: t(locale, "job", "detail.errorHeading"), body: t(locale, "job", "detail.errorBody"), onRetry };
}

/** Updates the browser tab title once the job is known (T078: a title for the tab and back-navigation). */
function useJobDocumentTitle(title: string | undefined): void {
  useEffect(() => {
    if (title) document.title = `${title} — TechLatam`;
  }, [title]);
}

/**
 * The job detail route's data half (T078). `jobId` is `undefined` for a
 * missing or malformed `?id=`. `useJob` is still called every render
 * (Rules of Hooks forbid calling it conditionally) with `""` as a
 * fallback id, but its result is never shown: the `!enabled` branch
 * below renders the same graceful message immediately regardless of
 * what that request does, so a bad link fails gracefully (a message and
 * a route back) rather than as a thrown error boundary (edge case: "a
 * job id that is not a UUID").
 *
 * A real 404 (WP06's `handleGetJob`, "a job that disappears between
 * list and detail") is told apart from any other failure by `ApiError`'s
 * `status`, same pattern as `JobList`'s `errorKindOf`
 * (`components/app/list/job-list.tsx`) — a kill-switch or network
 * failure must not render as "this job doesn't exist."
 */
export function JobDetailView({
  jobId,
  locale,
}: {
  readonly jobId: string | undefined;
  readonly locale: Locale;
}): ReactElement {
  const query = useJob(jobId ?? "");
  const enabled = Boolean(jobId);
  useJobDocumentTitle(enabled ? query.data?.title : undefined);

  if (!enabled) {
    return <JobDetailMessage locale={locale} {...notFoundMessage(locale, "detail.invalidId")} />;
  }
  if (query.isLoading) {
    return (
      <div role="status" aria-live="polite" className="px-5 py-8 text-sm text-muted sm:px-6">
        {t(locale, "job", "detail.loading")}
      </div>
    );
  }
  if (query.error) {
    const isNotFound = query.error instanceof ApiError && query.error.status === 404;
    const onRetry = (): void => {
      void query.refetch();
    };
    return <JobDetailMessage locale={locale} {...errorMessage(locale, isNotFound, onRetry)} />;
  }
  if (!query.data) {
    return <JobDetailMessage locale={locale} {...notFoundMessage(locale, "detail.notFoundBody")} />;
  }
  return <JobDetailContent job={query.data} locale={locale} />;
}
