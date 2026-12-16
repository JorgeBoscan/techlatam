import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { FADE_MS, FINISHED_HOLD_MS, type HoldStage, useFinishHold } from "./ai-run-hold";

function reduceMotion(reduce: boolean): void {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: reduce && query === "(prefers-reduced-motion: reduce)",
    media: query,
  }));
}

beforeEach(() => {
  vi.useFakeTimers();
  reduceMotion(false);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function hold(initial: { running: boolean; done: boolean }) {
  return renderHook((props: { running: boolean; done: boolean }) => useFinishHold(props.running, props.done), {
    initialProps: initial,
  });
}

/** Every stage the hook reports while a run goes from running to done, in order, by the clock. */
async function stagesAfterDone(): Promise<HoldStage[]> {
  const view = hold({ running: true, done: false });
  const seen: HoldStage[] = [view.result.current];
  view.rerender({ running: false, done: true });
  seen.push(view.result.current);
  for (const ms of [FINISHED_HOLD_MS - 1, 1, FADE_MS - 1, 1]) {
    await act(() => vi.advanceTimersByTimeAsync(ms));
    seen.push(view.result.current);
  }
  return seen;
}

describe("useFinishHold", () => {
  it("holds Finished for about a second, then fades, then lets the results render, in that order", async () => {
    expect(await stagesAfterDone()).toEqual(["waiting", "finished", "finished", "fading", "fading", "results"]);
  });

  it("reduced motion keeps the order and skips the fade", async () => {
    reduceMotion(true);
    const stages = await stagesAfterDone();
    expect(stages).toEqual(["waiting", "finished", "finished", "results", "results", "results"]);
    expect(stages).not.toContain("fading");
  });

  it("a ranking that was already done when the page opened shows its results at once, with no Finished", () => {
    expect(hold({ running: false, done: true }).result.current).toBe("results");
  });

  it("a ranking that never ends in done (failed) never reaches Finished", async () => {
    const view = hold({ running: true, done: false });
    view.rerender({ running: false, done: false });
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(view.result.current).toBe("waiting");
  });

  it("clears its timers on unmount", () => {
    const view = hold({ running: true, done: false });
    view.rerender({ running: false, done: true });
    view.unmount();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("a new run after the results starts the hold again", async () => {
    const view = hold({ running: true, done: false });
    view.rerender({ running: false, done: true });
    await act(() => vi.advanceTimersByTimeAsync(FINISHED_HOLD_MS + FADE_MS));
    expect(view.result.current).toBe("results");
    view.rerender({ running: true, done: false });
    expect(view.result.current).toBe("waiting");
    view.rerender({ running: false, done: true });
    expect(view.result.current).toBe("finished");
  });
});
