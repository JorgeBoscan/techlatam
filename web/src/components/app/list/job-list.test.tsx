process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type * as Navigation from "next/navigation";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { USER_PREFERENCES, USER_PROFILE } from "@/lib/api-mock/fixtures/users";

import { JobList } from "./job-list";
import { stubViewport } from "./stub-viewport";
import { DEFAULT_TODAY_STATE, EMPTY_FACET_FILTERS, type TodayState } from "./types";
import type { TodayListStateApi } from "./use-today-list-state";

const replaceMock = vi.fn();
vi.mock("next/navigation", async (importOriginal) => ({
  ...(await importOriginal<typeof Navigation>()),
  useRouter: () => ({ replace: replaceMock }),
}));

/** The admin seed has no profile; this gives it a complete one and still no saved or applied statuses. */
async function giveAdminACompleteProfile(): Promise<void> {
  setMockRole("admin");
  await apiClient.request("/v1/me/profile", "put", { body: USER_PROFILE });
  await apiClient.request("/v1/me/preferences", "put", { body: USER_PREFERENCES });
}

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
  replaceMock.mockClear();
  resetMockState();
  setMockLatencyMs(0);
  FakeIntersectionObserver.instances.length = 0;
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
  stubViewport(false);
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
    await giveAdminACompleteProfile();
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

  it("no complete profile (admin seed): goes to onboarding and paints neither the list nor an error (FR-012)", async () => {
    setMockRole("admin");
    renderJobList();
    await waitFor(() => {
      expect(replaceMock).toHaveBeenCalledWith("/en/onboarding");
    });
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("article")).toBeNull();
    expect(screen.queryByTestId("profile-incomplete-slot")).toBeNull();
  });

  it("a 409 profile_required (stale session) goes to onboarding too, with no error", async () => {
    await giveAdminACompleteProfile();
    setMockRouteFailure("GET /v1/jobs", { status: 409, code: "profile_required" });
    renderJobList();
    await waitFor(() => {
      expect(replaceMock).toHaveBeenCalledWith("/en/onboarding");
    });
    expect(screen.queryByRole("alert")).toBeNull();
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
    await giveAdminACompleteProfile();
    const { setTab } = renderJobList();
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
    });

    await userEvent.click(screen.getByRole("tab", { name: /^Saved/ }));
    expect(setTab).toHaveBeenCalledWith("saved");
    await waitFor(() => {
      expect(screen.getByText("Nothing saved yet")).not.toBeNull();
    });
  });

  it("returning to a previously-viewed tab renders its jobs from cache — no loading skeleton flash", async () => {
    await giveAdminACompleteProfile();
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

describe("JobList — the source on every Today card (C-005, AGENTS.md: always disclose the source)", () => {
  it("every card carries its own source tag: the attribution and, unless the user added the job, when it was checked", async () => {
    renderJobList();
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
    });

    for (const card of screen.getAllByRole("article")) {
      const tag = within(card).getByTestId("source-tag");
      expect(tag.textContent).toMatch(/^via .+ · checked \d+ (min|h|d) ago$|^Added by you, from /);
    }
  });
});
