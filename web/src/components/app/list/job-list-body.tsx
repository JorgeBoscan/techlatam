import type { ReactElement } from "react";

import { JobCard } from "@/components/app/job/job-card";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import type { ListUiState } from "./derive-list-state";
import { ListError } from "./empty-states/list-error";
import { LoadingSkeleton, SkeletonCard } from "./empty-states/loading-skeleton";
import { NoJobsAtAll } from "./empty-states/no-jobs-at-all";
import { NoMatches } from "./empty-states/no-matches";
import { NoNewMatches } from "./empty-states/no-new-matches";
import { NoSaved } from "./empty-states/no-saved";
import { ProfileIncomplete } from "./empty-states/profile-incomplete";
import type { TodayFacetFilters, TodayTab } from "./types";

type Job = components["schemas"]["Job"];

export interface JobListBodyProps {
  readonly locale: Locale;
  readonly uiState: ListUiState;
  readonly jobs: readonly Job[];
  readonly filters: TodayFacetFilters;
  readonly onClearFilters: (filters: TodayFacetFilters) => void;
  readonly onRetry: () => void;
  readonly tab: TodayTab;
  readonly phone: boolean;
  readonly country?: string | undefined;
  readonly onSeeAll: () => void;
  readonly hasNextPage: boolean;
  readonly isFetchingNextPage: boolean;
  readonly sentinelRef: React.RefObject<HTMLDivElement | null>;
}

/** The populated list: every job through WP15's `JobCard`, the sentinel, and either the loading-more or end-of-list status. */
function PopulatedList({
  locale,
  jobs,
  phone,
  country,
  hasNextPage,
  isFetchingNextPage,
  sentinelRef,
}: Pick<
  JobListBodyProps,
  "locale" | "jobs" | "phone" | "country" | "hasNextPage" | "isFetchingNextPage" | "sentinelRef"
>): ReactElement {
  return (
    <div className={phone ? "flex flex-col gap-3.5" : "flex flex-col gap-4"}>
      {jobs.map((job) => (
        <JobCard key={job.id} job={job} locale={locale} phone={phone} country={country} />
      ))}
      {/* Not focusable (no tabIndex, no interactive role) — WP02's a11y
          check and T074's "classic infinite-scroll accessibility failure"
          both care that this element is invisible to keyboard/AT users. */}
      <div ref={sentinelRef} aria-hidden="true" className="h-px" />
      {isFetchingNextPage ? (
        <div className={phone ? "flex flex-col gap-3.5" : "flex flex-col gap-4"}>
          <SkeletonCard phone={phone} />
          <p
            role="status"
            aria-live="polite"
            className="m-0 flex items-center justify-center gap-2.5 pt-1 pb-2 text-sm text-muted"
          >
            <svg
              aria-hidden="true"
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              strokeWidth={2.6}
              strokeLinecap="round"
              className="animate-spin [animation-duration:0.9s] motion-reduce:animate-none"
            >
              <circle cx="12" cy="12" r="9" className="stroke-border" />
              <path d="M12 3a9 9 0 0 1 9 9" className="stroke-muted" />
            </svg>
            {t(locale, "today", "list.loadingMore")}
          </p>
        </div>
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
  tab,
  phone,
  country,
  onSeeAll,
  hasNextPage,
  isFetchingNextPage,
  sentinelRef,
}: Readonly<JobListBodyProps>): ReactElement {
  switch (uiState.kind) {
    case "loading":
      return <LoadingSkeleton phone={phone} />;
    case "error":
      return <ListError locale={locale} kind={uiState.errorKind} onRetry={onRetry} />;
    case "profile-incomplete":
      return <ProfileIncomplete locale={locale} />;
    case "no-jobs-at-all":
      return tab === "new" ? <NoNewMatches locale={locale} onSeeAll={onSeeAll} /> : <NoJobsAtAll locale={locale} />;
    case "no-matches":
      return <NoMatches locale={locale} filters={filters} onClearFilters={onClearFilters} />;
    case "no-saved":
      return <NoSaved locale={locale} />;
    case "populated":
      return (
        <PopulatedList
          locale={locale}
          jobs={jobs}
          phone={phone}
          country={country}
          hasNextPage={hasNextPage}
          isFetchingNextPage={isFetchingNextPage}
          sentinelRef={sentinelRef}
        />
      );
  }
}
