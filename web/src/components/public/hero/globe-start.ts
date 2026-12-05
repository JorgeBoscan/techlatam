import { globePointSlices } from "./globe-data";

// When the globe may start: once the page has loaded and the browser is idle, and its points are built a slice
// at a time in idle moments, so neither the page load nor any single task pays for the globe.

// How long the browser may keep a request for an idle moment waiting.
const IDLE_TIMEOUT_MS = 2000;
// Without requestIdleCallback (Safari): the first start waits a little after load, later slices just yield.
const FIRST_FALLBACK_MS = 200;
const NEXT_FALLBACK_MS = 0;

/** Runs `run` at the browser's next idle moment (or after `fallbackMs` where there is none); returns the cancel. */
function whenIdle(run: () => void, fallbackMs: number): () => void {
  // Typed as optional: Safari has no requestIdleCallback.
  const idle = (window as Partial<Window>).requestIdleCallback?.(run, { timeout: IDLE_TIMEOUT_MS });
  if (idle === undefined) {
    const timer = window.setTimeout(run, fallbackMs);
    return () => {
      window.clearTimeout(timer);
    };
  }
  return () => {
    window.cancelIdleCallback(idle);
  };
}

/**
 * Builds the globe's points after the page has loaded, one slice per idle moment, then calls `ready` with them.
 * Returns the cancel function, safe to call at any time.
 */
export function buildPointsWhenIdle(ready: (points: Float32Array) => void): () => void {
  let cancelIdle = (): void => undefined;
  let cancelled = false;
  const slices = globePointSlices();
  const step = (): void => {
    const next = slices.next();
    if (next.done === true) {
      ready(next.value);
    } else {
      cancelIdle = whenIdle(step, NEXT_FALLBACK_MS);
    }
  };
  const onLoaded = (): void => {
    if (!cancelled) {
      cancelIdle = whenIdle(step, FIRST_FALLBACK_MS);
    }
  };
  if (document.readyState === "complete") {
    onLoaded();
  } else {
    window.addEventListener("load", onLoaded, { once: true });
  }
  return () => {
    cancelled = true;
    window.removeEventListener("load", onLoaded);
    cancelIdle();
  };
}
