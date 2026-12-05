"use client";

import type { ReactElement } from "react";
import { Suspense } from "react";

import { LoadingSkeleton } from "@/components/app/list/empty-states/loading-skeleton";
import { JobList } from "@/components/app/list/job-list";
import { useTodayListState } from "@/components/app/list/use-today-list-state";
import type { Locale } from "@/i18n/locales";

/**
 * Reads the active tab, sort and filters from `useTodayListState` (which calls `useSearchParams`) and renders
 * `JobList`. Split out of `TodayView` only so the `Suspense` boundary below wraps exactly the part that needs it
 * (Next's static export requires one around `useSearchParams`).
 */
function TodayListFromUrl({ locale }: { readonly locale: Locale }): ReactElement | null {
  const listState = useTodayListState();
  return <JobList locale={locale} listState={listState} />;
}

/**
 * The Today page's client half. A loading skeleton, not `null`, is the `Suspense` fallback: this is the page's
 * entire visible content on first paint.
 */
export function TodayView({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Suspense
      fallback={
        <div className="mx-auto w-full max-w-[1200px] p-4 min-[641px]:px-6 min-[641px]:py-8">
          <LoadingSkeleton />
        </div>
      }
    >
      <TodayListFromUrl locale={locale} />
    </Suspense>
  );
}
