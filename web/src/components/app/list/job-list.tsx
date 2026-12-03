"use client";

import { useQueryClient } from "@tanstack/react-query";
import type { ReactElement, ReactNode } from "react";
import { useCallback } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { useJobList } from "@/lib/queries/jobs";
import { keys } from "@/lib/queries/keys";
import { useSession } from "@/lib/queries/me";

import { deriveListState, type ListErrorKind } from "./derive-list-state";
import { FiltersDesktop } from "./filters/filters-desktop";
import { FiltersMobile } from "./filters/filters-mobile";
import { JobListBody } from "./job-list-body";
import { SortSelect } from "./sort-select";
import { TabsNav } from "./tabs-nav";
import { toBaselineListFilters, toListFilters } from "./to-list-filters";
import { todayStateKey } from "./today-url-state";
import { useEndOfListSentinel } from "./use-end-of-list-sentinel";
import { useScrollRestoration } from "./use-scroll-restoration";
import type { TodayListStateApi } from "./use-today-list-state";

function errorKindOf(error: Error | null): ListErrorKind | undefined {
  if (!error) return undefined;
  if (error instanceof ApiError) {
    if (error.status === 503) return "paused";
    if (error.status === 501) return "notImplemented";
  }
  return "generic";
}

/**
 * Today's ranked list (T070–T075): tabs, filters, sort, endless
 * scrolling and the four empty states, wired to WP06's `useJobList`
 * through `toListFilters`/`toBaselineListFilters` — never a query key
 * built by hand here (Review Guidance #1).
 */
export function JobList({
  locale,
  listState,
  missingProfileExplanation,
}: {
  readonly locale: Locale;
  readonly listState: TodayListStateApi;
  readonly missingProfileExplanation?: ReactNode;
}): ReactElement {
  const { state, setTab, setSort, setFilters } = listState;
  const queryClient = useQueryClient();
  const session = useSession();

  const listFilters = toListFilters(state);
  const primary = useJobList(listFilters);
  // The baseline (unfiltered) view of this tab — only used to tell "no
  // jobs at all" apart from "no matches for these filters" when the
  // primary list is empty (`derive-list-state.ts`'s precedence comment).
  const baseline = useJobList(toBaselineListFilters(state));

  const hasProfile = session.data?.onboarding.has_profile ?? true;
  const isLoading = primary.isLoading || session.isLoading;

  const uiState = deriveListState({
    tab: state.tab,
    filters: state.filters,
    hasProfile,
    isLoading,
    errorKind: errorKindOf(primary.error),
    jobs: primary.jobs,
    baseline: { isLoading: baseline.isLoading, jobs: baseline.jobs },
  });

  const sentinelRef = useEndOfListSentinel({
    hasNextPage: primary.hasNextPage,
    isFetchingNextPage: primary.isFetchingNextPage,
    fetchNextPage: primary.fetchNextPage,
  });

  useScrollRestoration({
    listKey: todayStateKey(state),
    jobsCount: primary.jobs.length,
    isLoading: primary.isLoading || primary.isFetchingNextPage,
    hasNextPage: primary.hasNextPage,
    fetchNextPage: primary.fetchNextPage,
  });

  const onRetry = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: keys.jobs.list(listFilters) });
  }, [queryClient, listFilters]);

  return (
    <div className="mx-auto flex max-w-[1200px] flex-col gap-6 px-5 py-8 sm:px-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="font-display text-2xl font-bold text-text">{t(locale, "today", "heading")}</h1>
        <div className="flex items-center gap-3">
          <FiltersMobile locale={locale} filters={state.filters} onChange={setFilters} />
          <SortSelect locale={locale} sort={state.sort} onChange={setSort} />
        </div>
      </div>
      <TabsNav locale={locale} tab={state.tab} onChange={setTab} />
      <div className="flex gap-8">
        <FiltersDesktop locale={locale} filters={state.filters} onChange={setFilters} />
        <div className="min-w-0 flex-1">
          <JobListBody
            locale={locale}
            uiState={uiState}
            jobs={primary.jobs}
            filters={state.filters}
            onClearFilters={setFilters}
            onRetry={onRetry}
            missingProfileExplanation={missingProfileExplanation}
            hasNextPage={primary.hasNextPage}
            isFetchingNextPage={primary.isFetchingNextPage}
            sentinelRef={sentinelRef}
          />
        </div>
      </div>
    </div>
  );
}
