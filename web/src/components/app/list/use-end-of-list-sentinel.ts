"use client";

import { useEffect, useRef } from "react";

export interface EndOfListSentinelOptions {
  readonly hasNextPage: boolean;
  readonly isFetchingNextPage: boolean;
  readonly fetchNextPage: () => Promise<unknown>;
}

/**
 * Drives endless scrolling (FR-034): an `IntersectionObserver` on a
 * sentinel element fetches the next page as the user approaches it, no
 * dependency beyond the platform API. F9 forbids a "Load more" button
 * in every state, including as a fallback — `jsdom` (component tests)
 * has no `IntersectionObserver`, so the branch below fetches once
 * automatically instead of rendering a button; the real browser branch
 * is exercised by Playwright (T074 edge case).
 *
 * `fetching.current` guards the "fast scroll past the sentinel fires
 * the observer callback several times before `isFetchingNextPage`'s
 * state update lands" edge case: without it, a fast scroll could start
 * two requests for the same cursor. `isFetchingNextPage` alone guards
 * every render after the first one re-renders with the flag set.
 */
export function useEndOfListSentinel({
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
}: EndOfListSentinelOptions): React.RefObject<HTMLDivElement | null> {
  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const fetching = useRef(false);

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node || !hasNextPage || isFetchingNextPage) {
      return undefined;
    }

    if (typeof IntersectionObserver === "undefined") {
      if (!fetching.current) {
        fetching.current = true;
        void fetchNextPage().finally(() => {
          fetching.current = false;
        });
      }
      return undefined;
    }

    const observer = new IntersectionObserver(
      (entries) => {
        const [entry] = entries;
        if (entry?.isIntersecting && !fetching.current) {
          fetching.current = true;
          void fetchNextPage().finally(() => {
            fetching.current = false;
          });
        }
      },
      { rootMargin: "200px" },
    );
    observer.observe(node);
    return () => {
      observer.disconnect();
    };
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);

  return sentinelRef;
}
