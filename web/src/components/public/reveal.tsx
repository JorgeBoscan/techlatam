import type { CSSProperties } from "react";

export type RevealType = "up" | "right" | "fade";

/**
 * The only way a landing block is marked for the scroll reveal (docs/design/pages/landing-reveal-mock.dc.html).
 * Spread it onto the element. The styles live in globals.css and apply only under `html.rv-ready`, a class
 * RevealObserver adds in the browser, so a page without JavaScript never hides anything.
 */
export function reveal(type: RevealType, delayMs = 0): { "data-reveal": RevealType; style: CSSProperties } {
  return { "data-reveal": type, style: { "--reveal-delay": `${String(delayMs)}ms` } as CSSProperties };
}

/** Delay of the `index`th card of a row: `start` plus `step` per card, never more than `cap`. */
export function staggerDelay(index: number, start: number, step: number, cap: number): number {
  return Math.min(start + index * step, cap);
}
