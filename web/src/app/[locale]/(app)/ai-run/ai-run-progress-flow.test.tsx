process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { type AiRunScenario, setMockAiRunScenario } from "@/lib/api-mock/ai-run";
import { indexedDbStore } from "@/lib/contact-store";

import { FADE_MS, FINISHED_HOLD_MS } from "./ai-run-hold";
import { AiRunView } from "./ai-run-view";

// The progress tracker end to end on the stand-in (FR-009, FR-010): the steps come from real requests, and the results
// wait for "Finished" and the fade. Timers are the test's own clock; no step is driven by one.

function reduceMotion(reduce: boolean): void {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: reduce && query === "(prefers-reduced-motion: reduce)",
    media: query,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

function renderPage(scenario: AiRunScenario) {
  setMockAiRunScenario(scenario);
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <AiRunView locale="en" />
    </QueryClientProvider>,
  );
}

const step = (label: string): string | null | undefined =>
  screen.getByText(label).closest("li")?.getAttribute("data-state");
const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const resultsShown = (): boolean => screen.queryByRole("heading", { name: "Results" }) !== null;
const runningCard = (): HTMLElement | null => screen.queryByTestId("ai-run-card-running");
/** Moves the clock 100 ms at a time until the card says Finished, so the hold is measured from its start. */
async function untilFinished(): Promise<void> {
  for (let i = 0; i < 100 && !finishedShown(); i += 1) await advance(100);
  expect(finishedShown()).toBe(true);
}
const finishedShown = (): boolean =>
  within(screen.getByTestId("ai-run-progress")).queryAllByText("Finished").length > 0;

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  vi.useFakeTimers({ shouldAdvanceTime: true });
  reduceMotion(false);
  const store = new Map<string, unknown>();
  vi.spyOn(indexedDbStore, "get").mockImplementation((key) => Promise.resolve(store.get(key)));
  vi.spyOn(indexedDbStore, "put").mockImplementation((key, value) => {
    store.set(key, value);
    return Promise.resolve();
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

async function startWithFile(user: ReturnType<typeof userEvent.setup>): Promise<void> {
  await user.upload(
    await screen.findByLabelText(/Choose a file/),
    new File(["%PDF stand-in"], "cv.pdf", { type: "application/pdf" }),
  );
  await user.click(screen.getByRole("button", { name: "Run this month's AI ranking" }));
}

describe("the tracker follows the real requests", () => {
  it("Reading CV while the CV is read, then Ranking matches, then Finished, a fade, and only then the results", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    renderPage("slowCv");
    await startWithFile(user);

    await screen.findByTestId("ai-run-progress");
    expect([step("Reading CV"), step("Ranking matches")]).toEqual(["active", "pending"]);
    expect(runningCard()?.textContent).toContain("Reading your CV and ranking your matches…");
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();

    await advance(4100); // the CV is read, the run starts
    await waitFor(() => {
      expect([step("Reading CV"), step("Ranking matches")]).toEqual(["done", "active"]);
    });

    await advance(2000); // the first poll said running
    expect(resultsShown()).toBe(false);
    await untilFinished(); // the second poll: done
    expect([step("Reading CV"), step("Ranking matches")]).toEqual(["done", "done"]);
    expect(resultsShown()).toBe(false);

    await advance(FINISHED_HOLD_MS - 250);
    expect(resultsShown()).toBe(false);
    expect(runningCard()?.className).not.toContain("opacity-0");
    await advance(300); // the hold ended: the card fades
    expect(runningCard()?.className).toContain("opacity-0");
    expect(runningCard()?.className).toContain("motion-safe:transition-opacity");
    expect(resultsShown()).toBe(false);

    await advance(FADE_MS);
    expect(runningCard()).toBeNull();
    expect(await screen.findByRole("heading", { name: "Results" })).toBeTruthy();
  });

  // v1-28 FR-003: with no CV read on this page the tracker has the ranking step alone, and the title does not name a CV.
  it("a run without a file shows only Ranking matches, with a title that names no CV", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    renderPage("available");
    await user.click(await screen.findByRole("button", { name: "Run this month's AI ranking" }));
    const tracker = await screen.findByTestId("ai-run-progress");
    expect(step("Ranking matches")).toBe("active");
    expect(within(tracker).queryByText("Reading CV")).toBeNull();
    expect(within(tracker).getAllByRole("listitem")).toHaveLength(1);
    expect(runningCard()?.textContent).toContain("Ranking your matches…");
    expect(runningCard()?.textContent).not.toMatch(/CV/);
    expect(within(tracker).getByRole("status").textContent).toBe("Ranking your matches…");
  });

  it("a reload mid-run shows Ranking matches alone, never an empty tracker, then finishes", async () => {
    renderPage("runningEnds");
    const tracker = await screen.findByTestId("ai-run-progress");
    expect(step("Ranking matches")).toBe("active");
    expect(within(tracker).queryByText("Reading CV")).toBeNull();

    await untilFinished(); // the first poll said running, the second one (3 s later) says done
    await advance(FINISHED_HOLD_MS + FADE_MS + 100);
    expect(resultsShown()).toBe(true);
    expect(runningCard()).toBeNull();
  });

  it("reduced motion: the same order, with no fade", async () => {
    reduceMotion(true);
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    renderPage("available");
    await user.click(await screen.findByRole("button", { name: "Run this month's AI ranking" }));
    await screen.findByTestId("ai-run-progress");
    await untilFinished(); // the first poll said running, the second one (3 s later) says done
    expect(resultsShown()).toBe(false);

    await advance(FINISHED_HOLD_MS - 250);
    expect(resultsShown()).toBe(false);
    expect(runningCard()?.className).not.toContain("opacity-0");
    await advance(300);
    expect(runningCard()).toBeNull(); // straight to the results, no fade in between
    expect(await screen.findByRole("heading", { name: "Results" })).toBeTruthy();
  });

  it("a failed ranking shows the failed card at once and never says Finished", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    renderPage("runFails");
    await user.click(await screen.findByRole("button", { name: "Run this month's AI ranking" }));
    await screen.findByTestId("ai-run-progress");
    await advance(3100); // the first poll said running, the second one (3 s later) says done
    expect(await screen.findByTestId("ai-run-card-failed")).toBeTruthy();
    expect(screen.queryByText("Finished")).toBeNull();
    expect(screen.queryByTestId("ai-run-progress")).toBeNull();
    await advance(3000);
    expect(screen.queryByText("Finished")).toBeNull();
    expect(resultsShown()).toBe(false);
  });

  it("a month already used shows its results at once, with no Finished", async () => {
    renderPage("used");
    expect(await screen.findByRole("heading", { name: "Results" })).toBeTruthy();
    expect(screen.queryByText("Finished")).toBeNull();
    expect(screen.queryByTestId("ai-run-progress")).toBeNull();
  });
});
