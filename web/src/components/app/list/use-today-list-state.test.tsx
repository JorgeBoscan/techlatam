process.env.NEXT_PUBLIC_API_MOCK = "1";

import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { useTodayListState } from "./use-today-list-state";

let searchParams = new URLSearchParams();

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
  useSearchParams: () => searchParams,
}));

/**
 * T071/T073: the URL reflects the active tab/sort/filters "without a
 * full navigation". `useTodayListState` reconciles that with "survives
 * a reload" by reading `useSearchParams()` once (on mount) and writing
 * every later change with `history.replaceState` directly — never
 * `router.replace`, which would re-run route matching and be
 * indistinguishable from a real navigation.
 */
describe("useTodayListState", () => {
  it("reads the initial tab/sort from the URL on mount", () => {
    searchParams = new URLSearchParams("tab=saved&sort=newest");
    const { result } = renderHook(() => useTodayListState());
    expect(result.current.state.tab).toBe("saved");
    expect(result.current.state.sort).toBe("newest");
  });

  it("setTab updates the URL with history.replaceState, never pushState", () => {
    searchParams = new URLSearchParams();
    const replaceSpy = vi.spyOn(window.history, "replaceState");
    const pushSpy = vi.spyOn(window.history, "pushState");

    const { result } = renderHook(() => useTodayListState());
    act(() => {
      result.current.setTab("saved");
    });

    expect(pushSpy).not.toHaveBeenCalled();
    expect(replaceSpy).toHaveBeenCalledWith(null, "", "/en/today?tab=saved");
    expect(result.current.state.tab).toBe("saved");

    replaceSpy.mockRestore();
    pushSpy.mockRestore();
  });

  it("setSort and setFilters also go through replaceState, each leaving the other's params alone", () => {
    searchParams = new URLSearchParams();
    const replaceSpy = vi.spyOn(window.history, "replaceState");
    const { result } = renderHook(() => useTodayListState());

    act(() => {
      result.current.setSort("salary");
    });
    expect(replaceSpy).toHaveBeenLastCalledWith(null, "", "/en/today?sort=salary");

    act(() => {
      result.current.setFilters({ ...result.current.state.filters, workMode: ["remote"] });
    });
    expect(replaceSpy).toHaveBeenLastCalledWith(null, "", "/en/today?sort=salary&work_mode=remote");

    replaceSpy.mockRestore();
  });
});
