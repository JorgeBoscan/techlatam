// The touch-target helper measures the real hit area (workspace, 2026-12-05): an invisible `::after` tap area counts,
// and a neighbour that is screen-reader-only, off-screen or a scroll region forces nothing. helpers.spec.ts keeps the
// older fixtures; these are the ones this rule added.
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { expect, test } from "@playwright/test";

import { expectTouchTargets } from "../helpers";

const fixturesDir = join(dirname(fileURLToPath(import.meta.url)), "../fixtures");
const fixtureUrl = (name: string): string => `file://${join(fixturesDir, name)}`;

/* eslint-disable sonarjs/no-skipped-tests -- test.skip(condition, reason) is Playwright's conditional skip; see helpers.spec.ts. */
test.describe("expectTouchTargets: the real hit area", () => {
  // The /connect docs links: 33px boxes on a 35px pitch, tiled to the pitch with an invisible ::after.
  test("passes links whose ::after tiles their hit areas edge to edge", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.goto(fixtureUrl("tight-spacing-pass-tiled-after.html"));
    await expectTouchTargets(page);
  });

  for (const [name, why] of [
    ["tight-spacing-fail-after-gap", "links whose ::after still leaves dead space between them"],
    ["tight-spacing-fail-sr-only-neighbour", "a 29px link whose only touching neighbour is screen-reader-only"],
    ["tight-spacing-fail-scroll-region-neighbour", "a 29px link whose only touching neighbour is a scroll region"],
  ] as const) {
    test(`still fails ${why}`, async ({ page }, testInfo) => {
      test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
      await page.goto(fixtureUrl(`${name}.html`));
      await expect(expectTouchTargets(page)).rejects.toThrow(/not exempt under the tight-spacing rule/);
    });
  }
});

// A natively disabled control takes no thumb (DECISIONS 2026-12-15): it is no target to size, and as a neighbour it
// forces nothing, so a 29px button whose only touching neighbour is disabled is not excused by it. The same pair
// with both enabled is the control: each touches the other, so the tight-spacing rule passes.
test.describe("expectTouchTargets: a disabled control", () => {
  const pair = (second: string): string => `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
    body { margin: 0 } button { display: block; box-sizing: border-box; width: 240px; height: 29px }
  </style></head><body><button type="button">one</button><button type="button"${second}>two</button></body></html>`;

  test("is no neighbour: the 29px button next to it still fails", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.setContent(pair(" disabled"));
    await expect(expectTouchTargets(page)).rejects.toThrow(/not exempt under the tight-spacing rule/);
  });

  test("the same pair with both enabled passes", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.setContent(pair(""));
    await expectTouchTargets(page);
  });

  test("two disabled 29px buttons are no targets to size", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "touch-target size is a phone-project concern");
    await page.setContent(
      pair(" disabled").replace('<button type="button">one</button>', '<button type="button" disabled>one</button>'),
    );
    await expectTouchTargets(page);
  });
});
/* eslint-enable sonarjs/no-skipped-tests -- end of the conditional-skip block. */
