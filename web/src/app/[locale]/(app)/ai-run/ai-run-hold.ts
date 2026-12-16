"use client";

import { useEffect, useState } from "react";

/** How long "Finished" stays on screen before the progress card fades out, and how long the fade takes. */
export const FINISHED_HOLD_MS = 1000;
export const FADE_MS = 300;

/**
 * Where the page is between a ranking ending and its results:
 * - `waiting`: the ranking has not ended;
 * - `finished`: it ended while the progress card was on screen: "Finished" shows;
 * - `fading`: the card fades out (never under reduced motion);
 * - `results`: results may render (also at once when the ranking was already done and no progress was seen).
 */
export type HoldStage = "waiting" | "finished" | "fading" | "results";

function prefersReducedMotion(): boolean {
  return typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/**
 * `running`: the progress card is on screen for a ranking in progress; `done`: the followed ranking is done. A failed
 * ranking never calls for the hold: `done` stays false.
 */
export function useFinishHold(running: boolean, done: boolean): HoldStage {
  const [seen, setSeen] = useState(false);
  const [elapsed, setElapsed] = useState<"none" | "finished" | "fading" | "gone">("none");
  if (running && !seen) setSeen(true);

  useEffect(() => {
    if (!done || !seen) {
      setElapsed("none");
      return;
    }
    setElapsed("finished");
    const reduced = prefersReducedMotion();
    const timers = [
      setTimeout(() => {
        setElapsed(reduced ? "gone" : "fading");
      }, FINISHED_HOLD_MS),
      ...(reduced
        ? []
        : [
            setTimeout(() => {
              setElapsed("gone");
            }, FINISHED_HOLD_MS + FADE_MS),
          ]),
    ];
    return () => {
      timers.forEach(clearTimeout);
    };
  }, [done, seen]);

  if (!done) return "waiting";
  if (!seen) return "results";
  if (elapsed === "none") return "finished";
  return elapsed === "gone" ? "results" : elapsed;
}
