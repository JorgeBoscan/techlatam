// Positive controls for the three shared helpers in ../helpers/ (T007).
// Each helper must demonstrably fail on its deliberately broken fixture —
// a helper that has never failed is one nobody can trust, and eighteen
// later WPs depend on these three — and pass on a trivially correct one.
// These specs are permanent, not throwaway: they are what keeps the
// helpers honest as the real pages are built on top of them.
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

const fixturesDir = join(dirname(fileURLToPath(import.meta.url)), "../fixtures");
const fixtureUrl = (name: string): string => `file://${join(fixturesDir, name)}`;

test.describe("expectNoHorizontalPageScroll", () => {
  test("fails on a page that overflows horizontally", async ({ page }) => {
    await page.goto(fixtureUrl("overflow.html"));
    await expect(expectNoHorizontalPageScroll(page)).rejects.toThrow(/scrolls horizontally/);
  });

  test("passes on a clean page", async ({ page }) => {
    await page.goto(fixtureUrl("clean.html"));
    await expectNoHorizontalPageScroll(page);
  });

  test("does not false-fail on a table scrolling inside its own container", async ({ page }) => {
    await page.goto(fixtureUrl("scrollable-table.html"));
    await expectNoHorizontalPageScroll(page);
  });
});

// Touch-target size is a phone-project concern. sonarjs disagrees with
// itself here: no-skipped-tests wants an early return instead of
// `test.skip(condition, reason)`, but explicit-test-skip wants exactly the
// opposite. `test.skip(condition, reason)` is Playwright's own documented
// conditional-skip API (and the correct one — it reports as skipped, not
// passed, in the test output), so this block satisfies explicit-test-skip
// and disables no-skipped-tests instead.
/* eslint-disable sonarjs/no-skipped-tests -- see the comment above this describe block. */
test.describe("expectTouchTargets", () => {
  test("fails on a 20x20px button", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("tiny-button.html"));
    await expect(expectTouchTargets(page)).rejects.toThrow(/below 44x44px/);
  });

  test("passes on a 44x44px button", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("clean.html"));
    await expectTouchTargets(page);
  });

  // WP23 FIX 2: a control's effective target is its wrapping <label>'s
  // box when one exists (the SwitchRow pattern), not the control's own
  // rendered box. Both directions, mutation-proof: the label is big
  // enough passes; the label being just as small as its content still
  // fails, so this is not a free pass for every label-wrapped control.
  test("passes a 20x20px button wrapped in a >=44x44px label (effective target)", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("label-wrapped-pass.html"));
    await expectTouchTargets(page);
  });

  test("still fails a 20x20px button wrapped in a label no bigger than its content", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("label-wrapped-fail.html"));
    await expect(expectTouchTargets(page)).rejects.toThrow(/below 44x44px/);
  });

  // WP23 FIX 2: an sr-only (position:absolute; clip-path:inset(50%)) link
  // has no pointer target at rest by design and must not be flagged —
  // but the mutation-proof direction matters just as much: a visible
  // control the same 1x1px size (no sr-only recipe) must still fail,
  // which "fails on a 20x20px button" above already covers; this is the
  // positive control for the sr-only exemption specifically, not a
  // free pass for every tiny element.
  test("does not flag an sr-only skip link (no pointer target at rest)", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("sr-only-link.html"));
    await expectTouchTargets(page);
  });

  // WP23 ITEM 1 (run 4): WCAG 2.2 SC 2.5.8's "Inline" exception — a
  // genuine inline-prose link under 44px passes. Mutation-proved in the
  // other direction by the three fixtures below: a link that is NOT
  // inline prose must still fail, in every shape run 3's sweep and this
  // amendment's own reasoning named.
  test("passes a link inside a sentence of running prose (WCAG 2.2 SC 2.5.8 Inline exception)", async ({
    page,
  }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("inline-sentence-link-pass.html"));
    await expectTouchTargets(page);
  });

  test("still fails a standalone inline link with no surrounding sentence", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("inline-sentence-link-fail-standalone.html"));
    await expect(expectTouchTargets(page)).rejects.toThrow(/below 44x44px/);
  });

  test("still fails a button-shaped link next to sentence text (display is not inline)", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("inline-sentence-link-fail-button.html"));
    await expect(expectTouchTargets(page)).rejects.toThrow(/below 44x44px/);
  });

  // job-card.tsx's own shape: a flex item next to a sibling <span> of
  // text. Flex blockification means its computed display is never
  // "inline", so the Inline exception must not swallow it — the exact
  // case this amendment is not allowed to break (ITEM 1's brief names
  // this fixture specifically).
  test("still fails job-card.tsx's shape: a flex-item title next to a sibling span of text", async ({
    page,
  }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("inline-sentence-link-fail-flex-sibling.html"));
    await expect(expectTouchTargets(page)).rejects.toThrow(/below 44x44px/);
  });

  // Tight-spacing rule (workspace decision 2026-12-04, option A): a
  // sub-44px target is exempt only when a touching interactive neighbour
  // forces the shortfall, with a 24px floor on both axes.
  test("passes 29px links touching edge to edge (tight-spacing rule)", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("tight-spacing-pass-touching.html"));
    await expectTouchTargets(page);
  });

  for (const [name, why] of [
    ["tight-spacing-fail-isolated", "an isolated small link"],
    ["tight-spacing-fail-below-floor", "23px links between touching neighbours (below the 24px floor)"],
    ["tight-spacing-fail-gap", "small links with a gap to their neighbours"],
    ["tight-spacing-fail-non-interactive", "a small link whose touching neighbours are not interactive"],
  ] as const) {
    test(`still fails ${why}`, async ({ page }, testInfo) => {
      test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
      await page.goto(fixtureUrl(`${name}.html`));
      await expect(expectTouchTargets(page)).rejects.toThrow(/not exempt under the tight-spacing rule/);
    });
  }
});
/* eslint-enable sonarjs/no-skipped-tests -- see the comment above this describe block. */

test.describe("expectNoAccessibilityViolations", () => {
  test("fails on an image with no alt attribute", async ({ page }) => {
    await page.goto(fixtureUrl("a11y-violation.html"));
    await expect(expectNoAccessibilityViolations(page)).rejects.toThrow(/image-alt/);
  });

  test("passes on a clean page", async ({ page }) => {
    await page.goto(fixtureUrl("clean.html"));
    await expectNoAccessibilityViolations(page);
  });

  test("does not false-fail a control named by img[alt] or svg > title", async ({ page }) => {
    await page.goto(fixtureUrl("a11y-named-by-image.html"));
    await expectNoAccessibilityViolations(page);
  });
});
