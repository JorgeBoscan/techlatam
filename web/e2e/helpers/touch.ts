import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";

const DEFAULT_SELECTOR = 'a, button, [role="button"], input, select, summary, [tabindex]:not([tabindex="-1"])';

interface Undersized {
  selector: string;
  width: number;
  height: number;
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
  const undersized = await page.evaluate((sel: string): Undersized[] => {
    const results: Undersized[] = [];
    for (const el of document.querySelectorAll(sel)) {
      if (isExemptFromSizing(el)) continue;
      const effective = effectiveRect(el);
      if (effective.width < 44 || effective.height < 44) {
        const tag = el.tagName.toLowerCase();
        const id = el.id ? `#${el.id}` : "";
        results.push({ selector: `${tag}${id}`, width: effective.width, height: effective.height });
      }
    }
    return results;

    // Both defined inside evaluate(): this function runs in the browser
    // via page.evaluate's serialization boundary, which cannot carry a
    // reference to a helper defined outside it.

    /** Not visible, not rendered, sr-only, or inline prose (see this function's doc comment) — no pointer target to measure, or WCAG 2.2 SC 2.5.8's "Inline" exception applies. */
    function isExemptFromSizing(el: Element): boolean {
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
      const own = el.getBoundingClientRect();
      const label = el.closest("label");
      if (label === null) return own;
      const labelRect = label.getBoundingClientRect();
      const left = Math.min(own.left, labelRect.left);
      const top = Math.min(own.top, labelRect.top);
      const right = Math.max(own.right, labelRect.right);
      const bottom = Math.max(own.bottom, labelRect.bottom);
      return new DOMRect(left, top, right - left, bottom - top);
    }
  }, selector);

  expect(
    undersized,
    `found ${String(undersized.length)} touch target(s) below 44x44px: ${undersized
      .map((u) => `${u.selector} (${u.width.toFixed(0)}x${u.height.toFixed(0)}px)`)
      .join(", ")}`,
  ).toEqual([]);
}
