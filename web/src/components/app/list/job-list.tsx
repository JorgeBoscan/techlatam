"use client";

import { useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useProfileRedirect } from "@/components/app/onboarding-redirect";
import { isProfileRequired } from "@/components/providers/query-provider";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { useJobList } from "@/lib/queries/jobs";
import { keys } from "@/lib/queries/keys";
import { useSession } from "@/lib/queries/me";

import { deriveListState, type ListErrorKind } from "./derive-list-state";
import { JobListBody } from "./job-list-body";
import { toBaselineListFilters, toListFilters } from "./to-list-filters";
import { DesktopLayout, PhoneLayout } from "./today-layouts";
import { todayStateKey } from "./today-url-state";
import { useEndOfListSentinel } from "./use-end-of-list-sentinel";
import { useIsPhone } from "./use-is-phone";
import { useScrollRestoration } from "./use-scroll-restoration";
import type { TodayListStateApi } from "./use-today-list-state";

function errorKindOf(error: Error | null): ListErrorKind | undefined {
  // A 409 profile_required is not an error to show: the page is on its way to onboarding (useProfileRedirect).
  if (!error || isProfileRequired(error)) return undefined;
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
}: {
  readonly locale: Locale;
  readonly listState: TodayListStateApi;
}): ReactElement | null {
  const { state, setTab, setSort, setFilters } = listState;
  const isPhoneViewport = useIsPhone();
  const queryClient = useQueryClient();
  const session = useSession();

  const listFilters = toListFilters(state);
  const primary = useJobList(listFilters);
  // The baseline (unfiltered) view of this tab — only used to tell "no
  // jobs at all" apart from "no matches for these filters" when the
  // primary list is empty (`derive-list-state.ts`'s precedence comment).
  const baseline = useJobList(toBaselineListFilters(state));

  const onboarding = session.data?.onboarding;
  const onboardingDone = onboarding === undefined || onboarding.profile_complete;
  const redirecting = useProfileRedirect(locale, primary.error);
  const isLoading = primary.isLoading || session.isLoading || redirecting;

  const uiState = deriveListState({
    tab: state.tab,
    filters: state.filters,
    onboardingDone,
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

  if (isPhoneViewport === undefined) return null;
  const isPhone = isPhoneViewport;

  const body = (
    <JobListBody
      locale={locale}
      uiState={uiState}
      jobs={primary.jobs}
      filters={state.filters}
      onClearFilters={setFilters}
      onRetry={onRetry}
      tab={state.tab}
      phone={isPhone}
      country={primary.meta.country}
      onSeeAll={() => {
        setTab("all");
      }}
      hasNextPage={primary.hasNextPage}
      isFetchingNextPage={primary.isFetchingNextPage}
      sentinelRef={sentinelRef}
    />
  );
  const layoutProps = {
    locale,
    heading: t(locale, "today", "heading"),
    meta: primary.meta,
    state,
    setTab,
    setSort,
    setFilters,
    body,
    aiLink: uiState.kind === "populated",
  };

  return isPhone ? <PhoneLayout {...layoutProps} /> : <DesktopLayout {...layoutProps} />;
}
