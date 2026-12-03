"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { parseTodayUrlState, todayStateToSearch } from "./today-url-state";
import type { TodayFacetFilters, TodaySort, TodayState, TodayTab } from "./types";

export interface TodayListStateApi {
  readonly state: TodayState;
  readonly setTab: (tab: TodayTab) => void;
  readonly setSort: (sort: TodaySort) => void;
  readonly setFilters: (filters: TodayFacetFilters) => void;
}

/**
 * Today's tab/sort/filters state, reflected in the URL without a full
 * navigation (T071: "in place", T073: "sorted view is linkable"). The
 * URL is updated with `history.replaceState` directly rather than
 * Next's router — `router.replace` re-runs route matching and would be
 * indistinguishable from a real navigation to the "switching tabs does
 * not navigate" assertion; a raw `replaceState` changes only the
 * address bar and back/forward history entry, which is what F9's "in
 * place" means in practice. The initial state is read once, from
 * `useSearchParams()` (T071/T073: "survives a reload"), via the
 * `Suspense` boundary Next's static export requires around it — the
 * same pattern `account-menu.tsx` already uses for `LocaleMenu`.
 *
 * `history.replaceState` runs from a `useEffect`, never from inside the
 * `setState` updater itself: Next's app router patches
 * `history.replaceState` to resync its own state, and calling it
 * synchronously while React is still computing a state update produced
 * a real "Cannot update a component while rendering a different
 * component" warning during manual verification (`npm run dev` +
 * Playwright, this WP's handover note) — moving the URL write to an
 * effect keyed on `state` (skipping the first run, since the initial
 * state already came from the URL) removed it.
 */
export function useTodayListState(): TodayListStateApi {
  const searchParams = useSearchParams();
  const pathname = usePathname();
  const [state, setState] = useState<TodayState>(() => parseTodayUrlState(searchParams));
  const isFirstRender = useRef(true);

  useEffect(() => {
    if (isFirstRender.current) {
      isFirstRender.current = false;
      return;
    }
    window.history.replaceState(null, "", `${pathname}${todayStateToSearch(state)}`);
  }, [pathname, state]);

  const setTab = useCallback((tab: TodayTab) => {
    setState((prev) => ({ ...prev, tab }));
  }, []);

  const setSort = useCallback((sort: TodaySort) => {
    setState((prev) => ({ ...prev, sort }));
  }, []);

  const setFilters = useCallback((filters: TodayFacetFilters) => {
    setState((prev) => ({ ...prev, filters }));
  }, []);

  return useMemo(() => ({ state, setTab, setSort, setFilters }), [state, setTab, setSort, setFilters]);
}
