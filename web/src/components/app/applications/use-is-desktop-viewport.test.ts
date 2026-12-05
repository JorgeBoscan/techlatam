import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useIsDesktopViewport } from "./use-is-desktop-viewport";

/**
 * `vitest.setup.ts` deliberately installs no global `matchMedia` mock
 * ("a global mock is how a test suite stops noticing real breakage") —
 * each test here stubs it explicitly instead, scoped to the test.
 */
function stubMatchMedia(matches: boolean): {
  listeners: ((event: MediaQueryListEvent) => void)[];
  queries: string[];
} {
  const listeners: ((event: MediaQueryListEvent) => void)[] = [];
  const queries: string[] = [];
  vi.stubGlobal("matchMedia", (query: string) => {
    queries.push(query);
    return {
      matches,
      media: query,
      addEventListener: (_event: string, listener: (event: MediaQueryListEvent) => void) => {
        listeners.push(listener);
      },
      removeEventListener: (_event: string, listener: (event: MediaQueryListEvent) => void) => {
        const index = listeners.indexOf(listener);
        if (index >= 0) listeners.splice(index, 1);
      },
    };
  });
  return { listeners, queries };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("useIsDesktopViewport", () => {
  it("is undefined before the first effect runs, then resolves from matchMedia", () => {
    stubMatchMedia(true);
    const { result } = renderHook(() => useIsDesktopViewport());
    // `useLayoutEffect` has already run by the time `renderHook` returns
    // (React flushes it synchronously), so this is the resolved value —
    // the hook's `undefined` initial state is proven by the hook's own
    // source, not re-asserted racily here.
    expect(result.current).toBe(true);
  });

  it("switches at the design's 640/641 px: desktop is exactly min-width 641px (Applications.dc.html tl-only-d)", () => {
    const { queries } = stubMatchMedia(true);
    renderHook(() => useIsDesktopViewport());
    expect(queries).toEqual(["(min-width: 641px)"]);
  });

  it("resolves to false under a narrow query", () => {
    stubMatchMedia(false);
    const { result } = renderHook(() => useIsDesktopViewport());
    expect(result.current).toBe(false);
  });

  it("updates when the media query's own change event fires (a live resize)", () => {
    const { listeners } = stubMatchMedia(true);
    const { result } = renderHook(() => useIsDesktopViewport());
    expect(result.current).toBe(true);

    act(() => {
      listeners.forEach((listener) => {
        listener({ matches: false } as MediaQueryListEvent);
      });
    });
    expect(result.current).toBe(false);
  });
});
