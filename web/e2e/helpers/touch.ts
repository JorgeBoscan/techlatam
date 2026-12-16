import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";

const DEFAULT_SELECTOR = 'a, button, [role="button"], input, select, summary, [tabindex]:not([tabindex="-1"])';

interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

interface Swept {
  undersized: Undersized[];
  interactive: Box[];
}

interface Undersized {
  selector: string;
  width: number;
  height: number;
  box: Box;
}

/** Two boxes touch along `axis` (gap 0..1px, never an overlap) and share some span on the other axis. */
function touchesOnAxis(a: Box, b: Box, axis: "x" | "y"): boolean {
  const [aStart, aEnd, bStart, bEnd] =
    axis === "y" ? [a.top, a.bottom, b.top, b.bottom] : [a.left, a.right, b.left, b.right];
  const [aOStart, aOEnd, bOStart, bOEnd] =
    axis === "y" ? [a.left, a.right, b.left, b.right] : [a.top, a.bottom, b.top, b.bottom];
  const gap = Math.max(bStart - aEnd, aStart - bEnd);
  const sharesSpan = Math.min(aOEnd, bOEnd) - Math.max(aOStart, bOStart) > 0;
  // A box's own entry (or one nested in it) has a negative gap, so it never qualifies as its own neighbour.
  return gap >= -0.01 && gap <= 1 && sharesSpan;
}

/**
 * The tight-spacing rule (see expectTouchTargets): a 24px floor on both
 * axes, and on every axis short of 44px a touching interactive neighbour.
 */
function isTightSpacing(u: Undersized, interactive: Box[]): boolean {
  if (u.width < 24 || u.height < 24) return false;
  const touches = (axis: "x" | "y"): boolean => interactive.some((n) => touchesOnAxis(u.box, n, axis));
  return (u.height >= 44 || touches("y")) && (u.width >= 44 || touches("x"));
}

/**
 * The sweep, run in the browser through `page.evaluate`. Everything it uses is defined inside it: the function is
 * serialized across that boundary, so it cannot reach a helper declared outside.
 */
// eslint-disable-next-line max-lines-per-function -- runs in the browser; its helpers must live inside it (serialization boundary).
function sweepInBrowser(sel: string): Swept {
  const undersized: Undersized[] = [];
  const scroll = { x: window.scrollX, y: window.scrollY };
  for (const el of document.querySelectorAll(sel)) {
    if (isExemptFromSizing(el)) continue;
    const r = effectiveRect(el);
    if (r.width < 44 || r.height < 44) {
      const id = el.id ? `#${el.id}` : "";
      undersized.push({
        selector: `${el.tagName.toLowerCase()}${id}`,
        width: r.width,
        height: r.height,
        box: pageBox(r),
      });
    }
  }
  const interactive = undersized.length > 0 ? neighbourBoxes() : [];
  window.scrollTo(scroll.x, scroll.y);
  return { undersized, interactive };

  // Both defined inside evaluate(): this function runs in the browser
  // via page.evaluate's serialization boundary, which cannot carry a
  // reference to a helper defined outside it.

  /** Not visible, not rendered, sr-only, natively disabled (takes no input), or inline prose (see this function's doc comment) — no pointer target to measure, or WCAG 2.2 SC 2.5.8's "Inline" exception applies. */
  function isExemptFromSizing(el: Element): boolean {
    if (el.matches(":disabled")) return true;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return true;
    const style = getComputedStyle(el);
    if (style.display === "none" || style.visibility === "hidden") return true;
    if (style.position === "absolute" && style.clipPath === "inset(50%)") return true;
    return isInlineProse(el, style);
  }

  /**
   * WCAG 2.2 SC 2.5.8's "Inline" exception (see this function's doc
   * comment): true only when the element both renders as inline flow
   * (not blockified out of it by a flex/grid ancestor) AND sits among
   * other text in its immediate parent — i.e. it is part of a
   * sentence, not the sole content of its container.
   */
  function isInlineProse(el: Element, style: CSSStyleDeclaration): boolean {
    if (style.display !== "inline") return false;
    const parent = el.parentElement;
    if (parent === null) return false;
    let siblingText = "";
    for (const node of parent.childNodes) {
      if (node !== el) siblingText += node.textContent ?? "";
    }
    return siblingText.trim().length > 0;
  }

  /** The control's own box, unioned with its wrapping <label>'s box when one exists (see this function's doc comment). */
  function effectiveRect(el: Element): DOMRect {
    const own = hitRect(el);
    const label = el.closest("label");
    if (label === null) return own;
    const labelRect = label.getBoundingClientRect();
    const left = Math.min(own.left, labelRect.left);
    const top = Math.min(own.top, labelRect.top);
    const right = Math.max(own.right, labelRect.right);
    const bottom = Math.max(own.bottom, labelRect.bottom);
    return new DOMRect(left, top, right - left, bottom - top);
  }

  /**
   * The box that really answers a tap on `el`: its own box, grown along each side for as long as
   * `elementFromPoint` still lands on `el` or something inside it (an invisible `::after` tap area counts, a
   * margin does not). Probed outward from the box's centre pixel by pixel, and only
   * for a box that is short of 44px; a box already 44px on both axes is returned as is. Scrolls the element to
   * the middle of the viewport for the probe (elementFromPoint only sees the viewport); the caller restores it.
   */
  function hitRect(el: Element): DOMRect {
    const own = el.getBoundingClientRect();
    if (own.width >= 44 && own.height >= 44) return own;
    el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
    const box = el.getBoundingClientRect();
    const cx = box.left + box.width / 2;
    const cy = box.top + box.height / 2;
    const hits = (x: number, y: number): boolean => {
      // Chrome truncates a point just off the viewport edge onto the edge pixel, so refuse it here.
      if (x < 0 || y < 0 || x >= window.innerWidth || y >= window.innerHeight) return false;
      const found = document.elementFromPoint(x, y);
      return found !== null && el.contains(found);
    };
    if (!hits(cx, cy)) return box;
    // Whole pixels only: Chrome's hit test rounds a fractional point up, so a fractional probe lands one pixel late.
    const x0 = Math.floor(cx);
    const y0 = Math.floor(cy);
    const reach = (dx: number, dy: number): number => {
      let k = 0;
      while (k < 500 && hits(x0 + dx * (k + 1), y0 + dy * (k + 1))) k++;
      return k;
    };
    return new DOMRect(
      x0 - reach(-1, 0),
      y0 - reach(0, -1),
      reach(-1, 0) + reach(1, 0) + 1,
      reach(0, -1) + reach(0, 1) + 1,
    );
  }

  /** Hit boxes of every element a thumb could land on: rendered, not sr-only or clipped, not a scroll region, not natively disabled (it takes no thumb). */
  function neighbourBoxes(): Box[] {
    const boxes: Box[] = [];
    for (const el of document.querySelectorAll(sel)) {
      if (el.matches(":disabled")) continue;
      const r = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      if (r.width === 0 || r.height === 0 || style.display === "none" || style.visibility === "hidden") continue;
      if (isSrOnly(el, style) || isOffScreen(r) || isScrollRegion(el, style)) continue;
      boxes.push(pageBox(hitRect(el)));
    }
    return boxes;
  }

  /** Tailwind's `sr-only` recipe: absolute and clipped (or 1px), a control a sighted thumb never meets. */
  function isSrOnly(el: Element, style: CSSStyleDeclaration): boolean {
    if (style.position === "absolute" && style.clipPath === "inset(50%)") return true;
    const r = el.getBoundingClientRect();
    return style.position === "absolute" && r.width <= 1 && r.height <= 1 && style.overflow === "hidden";
  }

  /** Wholly outside the page (a skip link parked at -9999px, a transform off the edge). */
  function isOffScreen(r: DOMRect): boolean {
    const x = window.scrollX;
    return r.right + x <= 0 || r.bottom + window.scrollY <= 0 || r.left + x >= document.documentElement.scrollWidth;
  }

  /** A rect in page coordinates, so boxes measured after different scrolls compare. */
  function pageBox(r: DOMRect): Box {
    return {
      left: r.left + window.scrollX,
      top: r.top + window.scrollY,
      right: r.right + window.scrollX,
      bottom: r.bottom + window.scrollY,
    };
  }

  /** A focusable region that only scrolls (tabindex on an overflow box that has no link role): not a tap target. */
  function isScrollRegion(el: Element, style: CSSStyleDeclaration): boolean {
    if (!el.matches('[tabindex]:not([tabindex="-1"])') || el.matches("a, button, input, select, summary")) return false;
    return /(auto|scroll)/.test(`${style.overflowX} ${style.overflowY}`);
  }
}

/**
 * Fails if any interactive element is smaller than 44x44 CSS px
 * (NFR-003, web/AGENTS.md "touch targets ≥ 44 px"). Invisible elements
 * (display: none, zero-size boxes, hidden ancestors) are skipped — a
 * hidden element having a small box is not a touch-target violation
 * (T007 edge case).
 *
 * WP23 FIX 2 — measured before changing anything (never assumed): a
 * control wrapped in a `<label>` (e.g. `switch-row.tsx`'s `SwitchRow`,
 * `<label className="min-h-11" ...><Switch .../></label>`) is measured
 * against the *effective* target, the union of the control's own box and
 * its wrapping label's box, not the control's rendered box alone.
 * WCAG 2.2 SC 2.5.5 Target Size (Enhanced) defines "target" as the region
 * that responds to pointer input, not merely the element's own visual
 * box; a native `<label>` forwards a click anywhere inside it to the
 * control it labels (confirmed empirically here: clicking the far edge
 * of `SwitchRow`'s label, away from the switch thumb, toggled it —
 * `aria-checked` went `false` -> `true`), so the label's full area is
 * part of the real target region. Measured on this codebase's real
 * `SwitchRow`: the switch's own box is 48x28px (fails), its wrapping
 * label's box is 147.6x44px (passes) — the label is the honest target.
 * This does not apply to `<label>` ancestors in general, only to the
 * nearest one, matching the one-control-per-label pattern every wrapper
 * in this codebase uses (`SwitchRow` is the only one today).
 *
 * Also skips a Tailwind `sr-only` element (`header.tsx`'s skip-to-content
 * link: `position: absolute; clip-path: inset(50%)`, confirmed by
 * measuring its computed style here — a 1x1px box moved off-screen).
 * WCAG 2.5.5/2.5.8 Target Size apply to *pointer* inputs; an `sr-only`
 * element is the standard technique (WCAG Technique C7/G142: hiding
 * content from sighted users without `display: none`, which would also
 * hide it from assistive tech) for a control meant to be reached by
 * keyboard or screen reader, not seen or tapped, at rest — it has no
 * pointer target to measure until it gains focus, at which point
 * `focus:not-sr-only` (this codebase's pattern) gives it a real one.
 * Flagging its resting, intentionally-invisible box was a false
 * positive, not a finding.
 *
 * WP23 ITEM 1 (run 4, maintainer decision 2026-12-02): also exempts a
 * genuine inline-prose link — WCAG 2.2 SC 2.5.8 Target Size (Minimum)
 * (Level AA)'s "Inline" exception, carried into this requirement by
 * `web/AGENTS.md`/`docs/ARCHITECTURE.md §12` (both amended the same
 * day; see `docs/DECISIONS.md`). SC 2.5.8's own words: "The target is
 * in a sentence or its size is otherwise constrained by the line-height
 * of non-target text." Run 3's full sweep found 48 failures on exactly
 * four routes (`/sign-in`, `/maintenance`, `/faq`, `/terms`) that were
 * all this shape: a link inside a sentence of running prose
 * (`sign-in-card.tsx`'s consent text, `legal-page.tsx`'s Markdown body
 * links, `faq/page.tsx`'s "delete" answer, `maintenance/page.tsx`'s
 * mailto contact line) — enlarging one of these to 44px would make it
 * visibly bigger than the text around it for no reason the standard
 * requires.
 *
 * Detected STRUCTURALLY, not by tag, route or size, per the three
 * FORBIDDEN shapes this exemption must not become (a tag allowlist, a
 * route allowlist, a size threshold tuned to today's four routes):
 *   1. The element's own computed `display` is `inline` — not merely
 *      authored `display: inline` in source, but the value the browser
 *      actually resolves after layout. Confirmed empirically here: a
 *      flex item authored `display: inline` is blockified by its flex
 *      container (CSS Display Level 3 §2.7) and `getComputedStyle`
 *      reports `"block"` for it in this project's Chromium, not
 *      `"inline"` — which is exactly why this check, alone, already
 *      excludes `job-card.tsx`'s title link (a flex item of `flex
 *      flex-wrap items-baseline gap-2`) without needing a special case
 *      for it: that `<a>` is never `display: inline` once laid out.
 *   2. Its immediate parent contains other text besides the element's
 *      own — i.e. it is sitting among a sentence, not alone in its
 *      container. Checked against the parent's *other* children's
 *      `textContent`, not only direct Text-node siblings: this
 *      codebase's own inline links render surrounding prose two
 *      different ways — `legal-page.tsx`'s Markdown runs and
 *      `faq/page.tsx`'s answer text are literal Text-node siblings, but
 *      `sign-in-card.tsx`'s `ConsentText` wraps each non-link segment in
 *      its own `<span>` (`parts.map` -> `<span key={index}>{part}</span>`,
 *      confirmed by reading that component's source and by evaluating
 *      the real built page: the consent paragraph's children are
 *      `SPAN, A, SPAN, A, SPAN`, not raw text nodes) — a check that only
 *      looked for Text-node siblings would wrongly still flag that
 *      sentence's two links. Both conditions are required together:
 *      condition 1 alone is what keeps this from swallowing a link that
 *      merely sits next to other text inside a flex/grid row (the exact
 *      `job-card.tsx` shape) — such a link is never `display: inline`
 *      in the first place, so condition 2 never gets asked.
 *
 * TIGHT-SPACING RULE (workspace decision 2026-12-04, option A): the
 * design's spacing wins, and each target is as large as fits without
 * overlap. An element below 44px is exempt only when, on EACH axis that
 * is short of 44px, another visible interactive element touches its box
 * (gap of at most 1px, never an overlap) and shares some span with it on
 * the other axis. That proves a neighbour forces the shortfall (the
 * design's stack of links, e.g. the Legal index). A floor of 24px on BOTH
 * axes (WCAG 2.2 SC 2.5.8) applies regardless. Isolated links, links with
 * a gap to their neighbours, links next to non-interactive content and
 * anything under 24px still fail. Mutation-proved in `helpers.spec.ts`
 * (`fixtures/tight-spacing-*.html`).
 *
 * REAL HIT AREA (workspace, 2026-12-05): a target's size is the area that
 * answers a tap, not its CSS box. `hitRect` probes `elementFromPoint` outward
 * from the element, so an invisible `::after` tap area counts (the /connect
 * docs links: 33px boxes on a 35px pitch, tiled to the pitch). The same hit
 * boxes decide "touching", so tiled areas with no dead pixel pass, and areas
 * that leave a gap, an isolated link, or a neighbour that is sr-only,
 * off-screen, zero-size or a mere scroll region still fail
 * (`fixtures/tight-spacing-*.html`).
 *
 * MUTATION-PROVED BOTH DIRECTIONS (`helpers.spec.ts`,
 * `fixtures/inline-sentence-link-*.html`):
 *   - A genuine inline link under 44px now PASSES
 *     (`inline-sentence-link-pass.html`).
 *   - A link that is NOT inline prose still FAILS at 24px, in three
 *     shapes (`inline-sentence-link-fail-standalone.html`,
 *     `inline-sentence-link-fail-button.html`,
 *     `inline-sentence-link-fail-flex-sibling.html` — the last one is
 *     `job-card.tsx`'s own shape in miniature: a flex row with a
 *     sibling `<span>` of real text, proving condition 2 is not a free
 *     pass once a flex container is involved). `job-card.tsx`'s real
 *     `min-h-11` fix was temporarily reverted and the sweep re-run
 *     against the live page to confirm it still catches the regression
 *     (recorded in this WP's handover note, not asserted here, since a
 *     temporary revert has no honest permanent test form); it was then
 *     restored.
 */
export async function expectTouchTargets(page: Page, selector: string = DEFAULT_SELECTOR): Promise<void> {
  const { undersized: swept, interactive } = await page.evaluate(sweepInBrowser, selector);
  expectNoUndersized(swept.filter((u) => !isTightSpacing(u, interactive)));
}

/** Fails with the undersized targets and the rule they missed. */
function expectNoUndersized(undersized: Undersized[]): void {
  expect(
    undersized,
    `found ${String(undersized.length)} touch target(s) below 44x44px and not exempt under the tight-spacing rule (needs a touching interactive neighbour on the short axis and at least 24px on both axes): ${undersized
      .map((u) => `${u.selector} (${u.width.toFixed(0)}x${u.height.toFixed(0)}px)`)
      .join(", ")}`,
  ).toEqual([]);
}
