import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useScrollRestoration } from "./use-scroll-restoration";

// Mirrors the hook's own private `STORAGE_KEY` (not exported — this is
// the one piece of coupling a black-box test over this hook has to
// accept, since the hook deliberately keeps the key private).
const STORAGE_KEY = "techlatam:today-scroll-v1";

/**
 * This WP's lane has no detail route to link to (`job-card-seam.tsx`),
 * so none of these tests exercise a real round trip through a browser
 * navigation — see this WP's handover note. Every test below drives
 * `useScrollRestoration` directly: writes a `sessionStorage` record by
 * hand (standing in for "a previous mount's `pagehide` already saved
 * one"), renders the hook, and asserts on `window.scrollTo` / the
 * `fetchNextPage` spy / the record that's left in storage afterward.
 */
describe("useScrollRestoration (checkpoint 6)", () => {
  beforeEach(() => {
    sessionStorage.clear();
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("exits as soon as jobsCount >= the recorded target, then scrolls and clears the record", async () => {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ listKey: "k1", scrollY: 500, jobsCount: 10 }));
    const scrollTo = vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    const fetchNextPage = vi.fn().mockResolvedValue(undefined);

    renderHook(() => {
      useScrollRestoration({ listKey: "k1", jobsCount: 10, isLoading: false, hasNextPage: false, fetchNextPage });
    });
    await vi.runAllTimersAsync();

    expect(fetchNextPage).not.toHaveBeenCalled();
    expect(scrollTo).toHaveBeenCalledWith(0, 500);
    expect(sessionStorage.getItem(STORAGE_KEY)).toBeNull();
  });

  it("terminates at the 100-attempt poll ceiling and degrades (scrolls, clears) when pages never arrive", async () => {
    // `hasNextPage` stays true and `isLoading` stays false the whole
    // time, so every attempt takes the `fetchNextPage` branch rather
    // than the `wait()` branch — this is the "pages exist but the
    // target count never shows up" half of the ceiling.
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ listKey: "k1", scrollY: 300, jobsCount: 999 }));
    const scrollTo = vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    const fetchNextPage = vi.fn().mockResolvedValue(undefined);

    renderHook(() => {
      useScrollRestoration({ listKey: "k1", jobsCount: 0, isLoading: false, hasNextPage: true, fetchNextPage });
    });
    await vi.runAllTimersAsync();

    expect(fetchNextPage).toHaveBeenCalledTimes(100);
    expect(scrollTo).toHaveBeenCalledWith(0, 300);
    expect(sessionStorage.getItem(STORAGE_KEY)).toBeNull();
  });

  it("terminates at the poll ceiling and degrades when the first page never finishes loading", async () => {
    // `isLoading` stays true the whole time: every attempt takes the
    // `wait(50ms)` branch instead, never calling `fetchNextPage` at
    // all — the "first page in flight forever" half of the ceiling
    // (100 attempts x 50ms = 5s). The elapsed-time assertion below is
    // what makes this case non-vacuous: the documented past bug (see
    // `MAX_POLL_ATTEMPTS`' comment in the hook) was bailing out
    // immediately instead of waiting, and every other assertion here
    // holds identically whether the loop polled 100 times or exited on
    // attempt 0. Vitest's fake timers advance `Date.now()`, so the
    // elapsed fake time is the one observable that tells the two apart.
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ listKey: "k1", scrollY: 150, jobsCount: 5 }));
    const scrollTo = vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    const fetchNextPage = vi.fn().mockResolvedValue(undefined);

    const startedAt = Date.now();
    renderHook(() => {
      useScrollRestoration({ listKey: "k1", jobsCount: 0, isLoading: true, hasNextPage: true, fetchNextPage });
    });
    await vi.runAllTimersAsync();

    // At least 100 attempts x 50ms — mirrors the hook's private
    // MAX_POLL_ATTEMPTS and POLL_INTERVAL_MS, the same coupling the
    // title's "100-attempt" already has. A floor, not an exact match,
    // because the hook's final `requestAnimationFrame` adds one faked
    // frame on top (5008ms in practice). The bail-out regression yields
    // single-digit milliseconds, so the floor separates them cleanly.
    expect(Date.now() - startedAt).toBeGreaterThanOrEqual(5000);
    expect(fetchNextPage).not.toHaveBeenCalled();
    expect(scrollTo).toHaveBeenCalledWith(0, 150);
    expect(sessionStorage.getItem(STORAGE_KEY)).toBeNull();
  });

  it("bails without touching scroll or storage when the stored record is for a different list", async () => {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ listKey: "other-tab", scrollY: 500, jobsCount: 10 }));
    const scrollTo = vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    const fetchNextPage = vi.fn().mockResolvedValue(undefined);

    renderHook(() => {
      useScrollRestoration({ listKey: "k1", jobsCount: 0, isLoading: false, hasNextPage: true, fetchNextPage });
    });
    await vi.runAllTimersAsync();

    expect(fetchNextPage).not.toHaveBeenCalled();
    expect(scrollTo).not.toHaveBeenCalled();
    // Untouched, not cleared — it still belongs to the tab that wrote it.
    expect(sessionStorage.getItem(STORAGE_KEY)).not.toBeNull();
  });

  it("saves the current scroll position and jobs count on pagehide, keyed by listKey", () => {
    vi.spyOn(window, "scrollY", "get").mockReturnValue(777);
    const fetchNextPage = vi.fn().mockResolvedValue(undefined);

    renderHook(() => {
      useScrollRestoration({ listKey: "k1", jobsCount: 42, isLoading: false, hasNextPage: true, fetchNextPage });
    });
    window.dispatchEvent(new Event("pagehide"));

    expect(JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? "null")).toEqual({
      listKey: "k1",
      scrollY: 777,
      jobsCount: 42,
    });
  });
});
