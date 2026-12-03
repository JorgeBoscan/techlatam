"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import {
  applicationsStateToSearch,
  parseApplicationsUrlState,
  readStoredView,
  storeView,
} from "./applications-url-state";
import type { ApplicationsPageState, ApplicationsView } from "./types";
import { useIsDesktopViewport } from "./use-is-desktop-viewport";

export interface ApplicationsViewApi {
  readonly state: ApplicationsPageState;
  /** `undefined` while the viewport hasn't resolved yet (`useIsDesktopViewport`) — render a loading state, not a guess, for that one tick. */
  readonly isDesktop: boolean | undefined;
  /**
   * `state.view`, forced to `"list"` on a phone (T083/T085's edge case:
   * "a stored preference of 'board' on a phone: ignore it"). This is the
   * value every render actually uses to decide which tree to mount.
   */
  readonly effectiveView: ApplicationsView;
  readonly setView: (view: ApplicationsView) => void;
  readonly setQuery: (q: string) => void;
  readonly setShowClosed: (showClosed: boolean) => void;
}

/**
 * My applications' tab/search/view state, reflected in the URL without a
 * full navigation — the same `history.replaceState`-from-an-effect
 * pattern `use-today-list-state.ts` already established (see its own
 * comment for why `router.replace` is wrong here). The view switch
 * additionally persists to `localStorage` (T085), read once as the
 * initial fallback before the URL is consulted (the URL always wins when
 * both are present, same precedence `today-url-state.ts` gives "the URL
 * is the source of truth for a reload").
 */
export function useApplicationsView(): ApplicationsViewApi {
  const searchParams = useSearchParams();
  const pathname = usePathname();
  const isDesktop = useIsDesktopViewport();
  const [state, setState] = useState<ApplicationsPageState>(() =>
    parseApplicationsUrlState(searchParams, readStoredView() ?? "board"),
  );
  const isFirstRender = useRef(true);

  useEffect(() => {
    if (isFirstRender.current) {
      isFirstRender.current = false;
      return;
    }
    window.history.replaceState(null, "", `${pathname}${applicationsStateToSearch(state)}`);
  }, [pathname, state]);

  const setView = useCallback((view: ApplicationsView) => {
    storeView(view);
    setState((prev) => ({ ...prev, view }));
  }, []);

  const setQuery = useCallback((q: string) => {
    setState((prev) => ({ ...prev, q }));
  }, []);

  const setShowClosed = useCallback((showClosed: boolean) => {
    setState((prev) => ({ ...prev, showClosed }));
  }, []);

  const effectiveView: ApplicationsView = isDesktop === false ? "list" : state.view;

  return useMemo(
    () => ({ state, isDesktop, effectiveView, setView, setQuery, setShowClosed }),
    [state, isDesktop, effectiveView, setView, setQuery, setShowClosed],
  );
}
