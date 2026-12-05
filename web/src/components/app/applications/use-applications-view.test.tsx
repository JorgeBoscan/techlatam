import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useApplicationsView } from "./use-applications-view";

let searchParams = new URLSearchParams();

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/applications",
  useSearchParams: () => searchParams,
}));

function stubMatchMedia(matches: boolean): void {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches,
    media: query,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
});

describe("useApplicationsView", () => {
  it("defaults to board on a first desktop visit", () => {
    stubMatchMedia(true);
    searchParams = new URLSearchParams();
    const { result } = renderHook(() => useApplicationsView());
    expect(result.current.effectiveView).toBe("board");
  });

  it("forces list on a phone viewport even when the URL/stored preference says board", () => {
    stubMatchMedia(false);
    searchParams = new URLSearchParams("view=board");
    const { result } = renderHook(() => useApplicationsView());
    expect(result.current.isDesktop).toBe(false);
    expect(result.current.state.view).toBe("board");
    expect(result.current.effectiveView).toBe("list");
  });

  it("setView persists the choice to localStorage and updates the URL via replaceState, never pushState", () => {
    stubMatchMedia(true);
    searchParams = new URLSearchParams();
    const replaceSpy = vi.spyOn(window.history, "replaceState");
    const pushSpy = vi.spyOn(window.history, "pushState");

    const { result } = renderHook(() => useApplicationsView());
    act(() => {
      result.current.setView("list");
    });

    expect(pushSpy).not.toHaveBeenCalled();
    expect(replaceSpy).toHaveBeenCalledWith(null, "", "/en/applications?view=list");
    expect(result.current.effectiveView).toBe("list");
    expect(window.localStorage.getItem("tl.applicationsView")).toBe("list");

    replaceSpy.mockRestore();
    pushSpy.mockRestore();
  });

  it("setQuery and setShowClosed survive a view switch (T084 edge case)", () => {
    stubMatchMedia(true);
    searchParams = new URLSearchParams();
    const { result } = renderHook(() => useApplicationsView());
    expect(result.current.state.showClosed).toBe(true);

    act(() => {
      result.current.setQuery("backend");
      result.current.setShowClosed(false);
    });
    act(() => {
      result.current.setView("list");
    });

    expect(result.current.state.q).toBe("backend");
    expect(result.current.state.showClosed).toBe(false);
    expect(result.current.state.view).toBe("list");
  });
});
