process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";

import { JobList } from "./job-list";
import { DEFAULT_TODAY_STATE, EMPTY_FACET_FILTERS, type TodayState } from "./types";
import type { TodayListStateApi } from "./use-today-list-state";

/**
 * `jsdom` has no `IntersectionObserver` (T074 edge case) — stubbed here,
 * per file, not globally (vitest.setup.ts's own comment on why a global
 * mock is unwelcome). Unlike the real one, `trigger()` lets a test
 * decide exactly when the sentinel "intersects", so pagination in these
 * tests is deterministic instead of racing jsdom's timers.
 */
class FakeIntersectionObserver {
  static readonly instances: FakeIntersectionObserver[] = [];
  callback: IntersectionObserverCallback;
  constructor(callback: IntersectionObserverCallback) {
    this.callback = callback;
    FakeIntersectionObserver.instances.push(this);
  }
  observe(): void {
    /* no-op: the test calls trigger() explicitly */
  }
  disconnect(): void {
    /* no-op */
  }
  trigger(): void {
    this.callback([{ isIntersecting: true } as IntersectionObserverEntry], this as never);
  }
}

function renderJobList(initial: TodayState = DEFAULT_TODAY_STATE) {
  // `retry: false` — not the app's own default (query-provider.tsx
  // doesn't set one, so queries keep TanStack's default of 3 retries
  // with backoff), but set here so an induced-failure test doesn't
  // have to wait out the retry backoff: it only cares that the error
  // branch renders, not how many attempts preceded it.
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  let state = initial;
  const setTab = vi.fn((tab: TodayState["tab"]) => {
    state = { ...state, tab };
    rerender();
  });
  const setSort = vi.fn((sort: TodayState["sort"]) => {
    state = { ...state, sort };
    rerender();
  });
  const setFilters = vi.fn((filters: TodayState["filters"]) => {
    state = { ...state, filters };
    rerender();
  });

  function listState(): TodayListStateApi {
    return { state, setTab, setSort, setFilters };
  }

  const view = render(
    <QueryClientProvider client={client}>
      <JobList locale="en" listState={listState()} />
    </QueryClientProvider>,
  );

  function rerender(): void {
    view.rerender(
      <QueryClientProvider client={client}>
        <JobList locale="en" listState={listState()} />
      </QueryClientProvider>,
    );
  }

  return { ...view, rerender, setTab, setSort, setFilters, getState: () => state };
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  FakeIntersectionObserver.instances.length = 0;
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("JobList — empty states (Review Guidance #2/#3)", () => {
  it("an induced 503 renders the paused error, never an empty-list message", async () => {
    setMockRouteFailure("GET /v1/jobs", { status: 503 });
    renderJobList();

    await waitFor(() => {
      expect(screen.getByRole("alert")).not.toBeNull();
    });
    expect(screen.queryByText(/nothing matches/i)).toBeNull();
    expect(screen.queryByText(/no jobs/i)).toBeNull();
    expect(screen.getByRole("alert").textContent).toContain("paused");
  });

  it("the Saved tab, with nothing saved, shows the saved-tab empty state", async () => {
    // The default ("user") seed has one job pre-saved (fixtures/users.ts,
    // USER_INITIAL_STATUSES) precisely so other tests can exercise a
    // populated Saved tab — the admin seed starts with no statuses at all.
    setMockRole("admin");
    renderJobList({ ...DEFAULT_TODAY_STATE, tab: "saved" });
    await waitFor(() => {
      expect(screen.getByText("Nothing saved yet")).not.toBeNull();
    });
  });

  it("filters matching nothing (while the tab has other jobs) show the no-matches state, listing the filters", async () => {
    // The fixture reserves exactly this combination to return zero jobs (fixtures/jobs.ts, seniorityFor).
    renderJobList({
      ...DEFAULT_TODAY_STATE,
      tab: "all",
      filters: { ...EMPTY_FACET_FILTERS, roleFamily: ["design"], seniority: ["staff"] },
    });
    await waitFor(() => {
      expect(screen.getByText("Nothing matches these filters")).not.toBeNull();
    });
    expect(screen.getAllByText(/Design/).length).toBeGreaterThan(0);
  });

  it("no profile at all (admin seed), primary empty, explains the missing profile — outranking no-jobs-at-all/no-matches", async () => {
    setMockRole("admin");
    // The admin seed has no saved/applied statuses at all, so every job
    // counts as "new" (matchesStatusTab) — a facet combination the
    // fixture reserves to match nothing is what makes the primary query
    // empty here; derive-list-state.ts's precedence then has
    // `!hasProfile` win before the filters-vs-baseline check is even
    // reached (its own test file covers that precedence directly too).
    renderJobList({
      ...DEFAULT_TODAY_STATE,
      tab: "all",
      filters: { ...EMPTY_FACET_FILTERS, roleFamily: ["design"], seniority: ["staff"] },
    });
    await waitFor(() => {
      expect(screen.getByTestId("profile-incomplete-slot")).not.toBeNull();
    });
    expect(screen.queryByText(/the list fills in/i)).toBeNull();
  });
});

describe("JobList — endless scrolling (T074)", () => {
  it("never renders a 'Load more' button, in the loaded state or once the list ends", async () => {
    renderJobList();
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
    });

    for (const observer of FakeIntersectionObserver.instances) {
      act(() => {
        observer.trigger();
      });
    }
    await waitFor(() => {
      expect(screen.getByText("That's everything for now.")).not.toBeNull();
    });

    expect(screen.queryByRole("button", { name: /load more/i })).toBeNull();
  });

  it("the sentinel is never focusable", async () => {
    const { container } = renderJobList();
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
    });
    const focusable = container.querySelectorAll("[tabindex], a, button, input, select");
    for (const element of focusable) {
      expect(element.getAttribute("aria-hidden")).not.toBe("true");
    }
  });
});

describe("JobList — tabs (T071)", () => {
  it("tabs are buttons, not links — a click structurally cannot trigger a page navigation", () => {
    renderJobList();
    for (const tab of screen.getAllByRole("tab")) {
      expect(tab.tagName).toBe("BUTTON");
    }
  });

  it("switching tabs calls the state API's setTab, not a router/navigation call", async () => {
    setMockRole("admin");
    const { setTab } = renderJobList();
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
    });

    await userEvent.click(screen.getByRole("tab", { name: "Saved" }));
    expect(setTab).toHaveBeenCalledWith("saved");
    await waitFor(() => {
      expect(screen.getByText("Nothing saved yet")).not.toBeNull();
    });
  });

  it("returning to a previously-viewed tab renders its jobs from cache — no loading skeleton flash", async () => {
    setMockRole("admin");
    const { setTab } = renderJobList();
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
    });

    setTab("saved");
    await waitFor(() => {
      expect(screen.getByText("Nothing saved yet")).not.toBeNull();
    });

    setTab("new");
    // If this came from cache rather than a fresh fetch, the jobs are
    // present immediately — no intermediate `LoadingSkeleton` render to
    // wait out (T071: "a previously viewed tab comes back from cache
    // rather than refetching").
    expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
  });
});

describe("JobList — complete source object on Today (C-005, WP15 review-cycle-1 finding 1)", () => {
  it("renders every job through WP15's JobCard, carrying the full source object (name, attribution and a last-checked date), not the name/url-only seam", async () => {
    renderJobList();
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
    });

    // `job-card-seam.tsx` (deleted this cycle) rendered only `source.name`
    // and `source.url` via `card.source`/`card.openPosting` — its
    // `card.source` string was also "via {name}", so the `/^via /`
    // assertion below passes against either implementation and isn't
    // load-bearing by itself. Only `SourceBadge`'s locale-formatted
    // `source.retrieved_at` ("Last checked …") is new here; it is the
    // assertion that actually distinguishes the real `JobCard` from the
    // seam (confirmed by mutation: reverting to the seam reds only the
    // "Last checked" line).
    expect(screen.getAllByText(/^via |^Added by you/).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/Last checked/i).length).toBeGreaterThan(0);
  });
});
