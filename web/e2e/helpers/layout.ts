import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";

interface Overflower {
  selector: string;
  scrollWidth: number;
}

/**
 * Fails if the page itself scrolls horizontally (NFR-002). Measures
 * `document.documentElement`, never an arbitrary descendant: the area
 * rules explicitly allow a wide table or board to scroll inside its own
 * `overflow-x: auto` container, and a helper that also failed on that
 * container would produce false failures in WP09's stat tables and WP16's
 * board. No tolerance — a one-pixel overflow is still a horizontal
 * scrollbar on some platforms.
 */
export async function expectNoHorizontalPageScroll(page: Page): Promise<void> {
  const result = await page.evaluate((): { scrollWidth: number; clientWidth: number; offender: Overflower | null } => {
    const root = document.documentElement;
    const clientWidth = root.clientWidth;
    const scrollWidth = root.scrollWidth;
    if (scrollWidth <= clientWidth) {
      return { scrollWidth, clientWidth, offender: null };
    }
    // Finds the widest element that is NOT itself a scroll container (its
    // own overflow-x is visible/unset) — that is the element actually
    // pushing the page wide, as opposed to a table correctly scrolling
    // inside its own box.
    let widest: Overflower | null = null;
    for (const el of document.querySelectorAll("*")) {
      const style = getComputedStyle(el);
      if (style.overflowX === "auto" || style.overflowX === "scroll") continue;
      const rect = el.getBoundingClientRect();
      if (rect.right > clientWidth && (widest === null || rect.right > widest.scrollWidth)) {
        const tag = el.tagName.toLowerCase();
        const id = el.id ? `#${el.id}` : "";
        const cls = el.classList.length > 0 ? `.${Array.from(el.classList).join(".")}` : "";
        widest = { selector: `${tag}${id}${cls}`, scrollWidth: rect.right };
      }
    }
    return { scrollWidth, clientWidth, offender: widest };
  });

  const offenderMessage =
    result.offender === null
      ? "no single offending element was identified (check overflow-x: auto containers)"
      : `widest offender: ${result.offender.selector} (right edge at ${String(result.offender.scrollWidth)}px)`;

  expect(
    result.scrollWidth,
    `page scrolls horizontally: documentElement.scrollWidth=${String(result.scrollWidth)} > clientWidth=${String(result.clientWidth)}. ${offenderMessage}`,
  ).toBeLessThanOrEqual(result.clientWidth);
}
