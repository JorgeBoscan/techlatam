import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { buildPointsWhenIdle } from "./globe-start";

// A browser's idle moments, by hand: each requestIdleCallback waits until `idleMoment` runs it.
let waiting: (() => void)[];
const idleMoment = (): void => {
  waiting.shift()?.();
};
const readyState = vi.spyOn(document, "readyState", "get");

beforeEach(() => {
  waiting = [];
  readyState.mockReturnValue("complete");
  vi.stubGlobal(
    "requestIdleCallback",
    vi.fn((callback: () => void) => waiting.push(callback)),
  );
  vi.stubGlobal("cancelIdleCallback", vi.fn());
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("buildPointsWhenIdle", () => {
  it("builds the points one slice per idle moment, never as one block", () => {
    const ready = vi.fn();
    buildPointsWhenIdle(ready);
    let moments = 0;
    while (waiting.length > 0) {
      expect(ready).not.toHaveBeenCalled();
      idleMoment();
      moments++;
    }
    expect(moments).toBeGreaterThanOrEqual(10);
    expect(ready).toHaveBeenCalledTimes(1);
    const [points] = ready.mock.calls[0] as [Float32Array];
    expect(points.length).toBeGreaterThan(7 * 1000);
  });

  it("starts nothing until the page has loaded", () => {
    readyState.mockReturnValue("loading");
    buildPointsWhenIdle(vi.fn());
    expect(waiting).toHaveLength(0);
    window.dispatchEvent(new Event("load"));
    expect(waiting).toHaveLength(1);
  });

  it("stops when cancelled between slices, and when cancelled before the page loaded", () => {
    const ready = vi.fn();
    const cancelIdle = vi.fn();
    vi.stubGlobal("cancelIdleCallback", cancelIdle);
    const cancel = buildPointsWhenIdle(ready);
    idleMoment();
    cancel();
    expect(cancelIdle).toHaveBeenCalled();
    readyState.mockReturnValue("loading");
    const early = buildPointsWhenIdle(ready);
    early();
    window.dispatchEvent(new Event("load"));
    expect(waiting).toHaveLength(1); // only the first build's pending request, none from the cancelled one
    expect(ready).not.toHaveBeenCalled();
  });

  it("uses timers where there is no requestIdleCallback", () => {
    vi.stubGlobal("requestIdleCallback", undefined);
    vi.useFakeTimers();
    const ready = vi.fn();
    buildPointsWhenIdle(ready);
    expect(ready).not.toHaveBeenCalled();
    vi.advanceTimersByTime(300); // the 200 ms first wait, then a timer per slice
    expect(ready).toHaveBeenCalledTimes(1);
    vi.useRealTimers();
  });
});
