/**
 * Moves focus to an answer that just appeared (an error, a refusal card) and scrolls it to the middle first: the page
 * shrinks while a run request is in flight, so the answer can land under the phone's fixed bottom tab bar, and
 * `focus()` alone does not scroll an element that is already inside the viewport (WCAG 2.2, 2.4.11). jsdom has no
 * `scrollIntoView`, hence the guard.
 */
export function focusClear(element: HTMLElement | null): void {
  if (!element) return;
  if ("scrollIntoView" in element) element.scrollIntoView({ block: "center" });
  element.focus({ preventScroll: true });
}
