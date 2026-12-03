import type { ReactElement, ReactNode } from "react";

import { JobCard } from "@/components/app/job/job-card";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import type { ListUiState } from "./derive-list-state";
import { ListError } from "./empty-states/list-error";
import { LoadingSkeleton } from "./empty-states/loading-skeleton";
import { NoJobsAtAll } from "./empty-states/no-jobs-at-all";
import { NoMatches } from "./empty-states/no-matches";
import { NoSaved } from "./empty-states/no-saved";
import { ProfileIncompleteSlot } from "./empty-states/profile-incomplete-slot";
import type { TodayFacetFilters } from "./types";

type Job = components["schemas"]["Job"];

export interface JobListBodyProps {
  readonly locale: Locale;
  readonly uiState: ListUiState;
  readonly jobs: readonly Job[];
  readonly filters: TodayFacetFilters;
  readonly onClearFilters: (filters: TodayFacetFilters) => void;
  readonly onRetry: () => void;
  readonly missingProfileExplanation?: ReactNode;
  readonly hasNextPage: boolean;
  readonly isFetchingNextPage: boolean;
  readonly sentinelRef: React.RefObject<HTMLDivElement | null>;
}

/** The populated list: every job through WP15's `JobCard`, the sentinel, and either the loading-more or end-of-list status. */
function PopulatedList({
  locale,
  jobs,
  hasNextPage,
  isFetchingNextPage,
  sentinelRef,
}: Pick<JobListBodyProps, "locale" | "jobs" | "hasNextPage" | "isFetchingNextPage" | "sentinelRef">): ReactElement {
  return (
    <div className="flex flex-col gap-3">
      {jobs.map((job) => (
        <JobCard key={job.id} job={job} locale={locale} />
      ))}
      {/* Not focusable (no tabIndex, no interactive role) — WP02's a11y
          check and T074's "classic infinite-scroll accessibility failure"
          both care that this element is invisible to keyboard/AT users. */}
      <div ref={sentinelRef} aria-hidden="true" className="h-px" />
      {isFetchingNextPage ? (
        <p role="status" aria-live="polite" className="py-4 text-center text-sm text-muted">
          {t(locale, "today", "list.loadingMore")}
        </p>
      ) : (
        !hasNextPage && (
          <p role="status" className="py-4 text-center text-sm text-muted">
            {t(locale, "today", "list.endOfList")}
          </p>
        )
      )}
    </div>
  );
}

/**
 * Renders Today's one `ListUiState` (`derive-list-state.ts`) — loading,
 * error, one of the four empty states, or the populated list with its
 * endless-scroll footer. Every branch here is a render, never a
 * decision: the branch itself is decided exactly once, upstream.
 */
export function JobListBody({
  locale,
  uiState,
  jobs,
  filters,
  onClearFilters,
  onRetry,
  missingProfileExplanation,
  hasNextPage,
  isFetchingNextPage,
  sentinelRef,
}: Readonly<JobListBodyProps>): ReactElement {
  switch (uiState.kind) {
    case "loading":
      return <LoadingSkeleton />;
    case "error":
      return <ListError locale={locale} kind={uiState.errorKind} onRetry={onRetry} />;
    case "profile-incomplete":
      return <ProfileIncompleteSlot explanation={missingProfileExplanation} />;
    case "no-jobs-at-all":
      return <NoJobsAtAll locale={locale} />;
    case "no-matches":
      return <NoMatches locale={locale} filters={filters} onClearFilters={onClearFilters} />;
    case "no-saved":
      return <NoSaved locale={locale} />;
    case "populated":
      return (
        <PopulatedList
          locale={locale}
          jobs={jobs}
          hasNextPage={hasNextPage}
          isFetchingNextPage={isFetchingNextPage}
          sentinelRef={sentinelRef}
        />
      );
  }
}
