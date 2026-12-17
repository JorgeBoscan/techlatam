/**
 * Moves focus to an answer that just appeared (an error, a refusal card) and scrolls it into view by the least amount
 * (`nearest`: an answer already on screen stays where it is). The page shrinks while a run request is in flight, so the
 * answer can land under the phone's fixed bottom tab bar, and `focus()` alone does not scroll an element that is
 * already inside the viewport (WCAG 2.2, 2.4.11). The targets carry `FOCUS_MARGIN`, so `nearest` stops clear of the
 * sticky header and the tab bar. jsdom has no `scrollIntoView`, hence the guard.
 */
export function focusClear(element: HTMLElement | null): void {
  if (!element) return;
  if ("scrollIntoView" in element) element.scrollIntoView({ block: "nearest" });
  element.focus({ preventScroll: true });
}

/** The scroll margin of a `focusClear` target: the sticky header's height (the design's `[id]` margin) on top and bottom. */
export const FOCUS_MARGIN = "scroll-my-[84px]";
