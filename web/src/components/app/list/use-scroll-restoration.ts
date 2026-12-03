"use client";

import { useEffect, useRef } from "react";

interface ScrollRecord {
  readonly listKey: string;
  readonly scrollY: number;
  readonly jobsCount: number;
}

// `sessionStorage`, not a query cache entry: a full browser navigation to
// `/jobs/[id]` (WP15) and back reloads this page from scratch, so
// anything kept only in memory — including TanStack Query's cache — is
// gone by the time Today remounts. This key is bookkeeping for that one
// round trip, never a TanStack Query key (Review Guidance #1 is about
// `keys.ts`, not this).
const STORAGE_KEY = "techlatam:today-scroll-v1";

function readRecord(): ScrollRecord | undefined {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY);
    return raw ? (JSON.parse(raw) as ScrollRecord) : undefined;
  } catch {
    // Private mode / storage disabled (spec.md Edge Cases: "localStorage
    // unavailable ... never break a page"): scroll restoration is a nice-
    // to-have, not a page-breaking failure.
    return undefined;
  }
}

function writeRecord(record: ScrollRecord): void {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(record));
  } catch {
    // See readRecord — nothing to restore later either, which is fine.
  }
}

function clearRecord(): void {
  try {
    sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Nothing to clean up if storage never accepted the write.
  }
}

export interface ScrollRestorationOptions {
  /** A token identifying the current tab/sort/filters — not a query key, see STORAGE_KEY's comment. */
  readonly listKey: string;
  readonly jobsCount: number;
  readonly isLoading: boolean;
  readonly hasNextPage: boolean;
  readonly fetchNextPage: () => Promise<unknown>;
}

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function nextFrame(): Promise<void> {
  return new Promise((resolve) => {
    requestAnimationFrame(() => {
      resolve();
    });
  });
}

// A hard ceiling on the restoration poll below, found necessary during
// manual verification (`npm run dev` + Playwright): the first version
// of this loop bailed out the instant it was asked for jobs that
// weren't loaded *yet* (the initial page still in flight) rather than
// not loaded *at all*, calling `scrollTo` against a document that was
// still too short and clamping the restored position.
// ponytail: a fixed 5s poll ceiling, not a real "query settled" signal
// — wiring that through would mean this hook taking TanStack's
// `isFetching`/`status` instead of the plain booleans it takes now;
// revisit if a real slow-network case ever needs longer than this.
const MAX_POLL_ATTEMPTS = 100;
const POLL_INTERVAL_MS = 50;

/**
 * Preserves scroll position across a round trip to a job's detail route
 * (T074: "the most common complaint about this pattern"). Saves on
 * `pagehide` — the event that reliably fires right before the browser
 * navigates away, including to a plain `<a href>` job link — and, on
 * return, re-fetches pages until at least as many jobs are loaded as
 * before, then restores the saved scroll offset.
 *
 * WP15: `pagehide` only fires on a full-document navigation. This lane
 * has no `next/link` under `src/` (every job link is a plain
 * `<a href>`), which is the only reason `save()` below ever runs today.
 * If the job card you swap in (`job-card-seam.tsx`'s replacement) links
 * to the detail route with `next/link` instead, the browser does a
 * client-side transition and `pagehide` never fires — this hook goes
 * silently inert, no test fails, no error, scroll position just stops
 * restoring. See this WP's handover note.
 */
interface RestoreLoopRefs {
  readonly jobsCount: React.RefObject<number>;
  readonly isLoading: React.RefObject<boolean>;
  readonly hasNextPage: React.RefObject<boolean>;
  readonly cancelled: { current: boolean };
}

/**
 * Waits for at least `record.jobsCount` jobs to be loaded, then scrolls.
 * Three refs, not three plain values, because this reads them across an
 * `await` — see `MAX_POLL_ATTEMPTS`'s comment for why the "still
 * loading the first page" case needs a wait rather than an immediate
 * bail-out.
 */
async function runRestoreLoop(
  record: ScrollRecord,
  refs: RestoreLoopRefs,
  fetchNextPage: () => Promise<unknown>,
): Promise<void> {
  for (let attempt = 0; attempt < MAX_POLL_ATTEMPTS && !refs.cancelled.current; attempt += 1) {
    if (refs.jobsCount.current >= record.jobsCount) break;
    if (refs.isLoading.current) {
      await wait(POLL_INTERVAL_MS);
      continue;
    }
    if (!refs.hasNextPage.current) break;
    await fetchNextPage();
  }
  if (refs.cancelled.current) return;
  // One more frame so the newly-rendered jobs have a layout the browser
  // can actually scroll to — the bug `MAX_POLL_ATTEMPTS`'s comment
  // describes was this exact step missing, not the polling itself.
  await nextFrame();
  // `cancelled.current` can flip to `true` during the `await` above
  // (the effect's cleanup runs on unmount) — not provably unreachable,
  // even though the type checker, looking only at this function's own
  // control flow, thinks it is.
  // eslint-disable-next-line @typescript-eslint/no-unnecessary-condition -- see comment above.
  if (!refs.cancelled.current) {
    window.scrollTo(0, record.scrollY);
  }
}

export function useScrollRestoration({
  listKey,
  jobsCount,
  isLoading,
  hasNextPage,
  fetchNextPage,
}: ScrollRestorationOptions): void {
  const jobsCountRef = useRef(jobsCount);
  const isLoadingRef = useRef(isLoading);
  const hasNextPageRef = useRef(hasNextPage);
  jobsCountRef.current = jobsCount;
  isLoadingRef.current = isLoading;
  hasNextPageRef.current = hasNextPage;

  useEffect(() => {
    const save = (): void => {
      writeRecord({ listKey, scrollY: window.scrollY, jobsCount: jobsCountRef.current });
    };
    window.addEventListener("pagehide", save);
    return () => {
      window.removeEventListener("pagehide", save);
    };
  }, [listKey]);

  useEffect(() => {
    const record = readRecord();
    if (record?.listKey !== listKey) {
      return undefined;
    }
    const cancelled = { current: false };
    void runRestoreLoop(
      record,
      { jobsCount: jobsCountRef, isLoading: isLoadingRef, hasNextPage: hasNextPageRef, cancelled },
      fetchNextPage,
    ).then(() => {
      if (!cancelled.current) clearRecord();
    });
    return () => {
      cancelled.current = true;
    };
    // Runs once per `listKey` on mount/tab change — `fetchNextPage`'s
    // identity is intentionally excluded: including it would re-run this
    // restoration loop every time react-query recreates the function,
    // not only when the tab/filters actually change.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- see comment above.
  }, [listKey]);
}
