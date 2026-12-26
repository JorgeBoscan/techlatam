// The responsive sweep (T099, SC-003: "every page passes at phone and
// desktop sizes"). Enumerates every route from `../routes.ts`'s `ROUTES`
// — not a private list here (see that file's own header on why a private
// list is how the next route gets missed) — across every locale, the
// supported-floor phone width (360px, the untested floor; AGENTS.md
// "every page must work from 360 px"), the project's own phone viewport
// (390x844) and desktop (1440x900), in both themes.
//
// `/today` is checked FIRST, deliberately: a 3371px horizontal overflow
// was measured there by hand before this spec existed (see this WP's
// handover note for the cause and the fix). Putting it first means a
// `--reporter=list` run surfaces that specific regression before anything
// else, not buried after twenty other routes.
import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { skipWhen } from "../design/lib/skip";
import { expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";
import { type Locale, type Route, ROUTES } from "../routes";

const LOCALES: readonly Locale[] = ["en", "es", "pt"];
const THEMES = ["light", "dark"] as const;
const VIEWPORTS = [
  { width: 360, height: 800, label: "360x800" },
  { width: 390, height: 844, label: "390x844" },
  { width: 1440, height: 900, label: "1440x900" },
] as const;

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

function pathFor(route: Route, locale: Locale): string {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return route.pathByLocale?.[locale] ?? route.path;
}

function urlFor(route: Route, locale: Locale): string {
  const path = pathFor(route, locale);
  return path === "/" ? `/${locale}` : `/${locale}${path}`;
}

async function gotoRoute(page: Page, route: Route, locale: Locale): Promise<void> {
  if (route.seedRole) {
    // Same mechanism onboarding.spec.ts's `switchToBlankAccount` uses:
    // seed the role before the page's own scripts run (Playwright's
    // documented way — see that file's header comment for why a second
    // `page.goto` after the fact does not work here).
    await page.addInitScript(
      (seed: { key: string; role: string }) => {
        window.localStorage.setItem(seed.key, seed.role);
      },
      { key: E2E_ROLE_STORAGE_KEY, role: route.seedRole },
    );
  }
  await page.goto(urlFor(route, locale));
}

// Sorted so `/today` runs first (see header comment), everything else in
// the order routes.ts lists it — stable, not alphabetical, so the list's
// own grouping (public first, then signed-in) stays legible in output.
const TODAY_ROUTES = ROUTES.filter((route) => route.path === "/today");
const OTHER_ROUTES = ROUTES.filter((route) => route.path !== "/today");
const ORDERED_ROUTES = [...TODAY_ROUTES, ...OTHER_ROUTES];

// The exact combination count this file runs, printed once at collection
// time rather than hand-typed in a handover note that can drift from the
// loop below: `ORDERED_ROUTES.length * LOCALES.length * VIEWPORTS.length *
// THEMES.length`.
console.warn(
  `responsive.spec.ts: ${String(ORDERED_ROUTES.length)} routes x ${String(LOCALES.length)} locales x ` +
    `${String(VIEWPORTS.length)} viewports x ${String(THEMES.length)} themes = ` +
    `${String(ORDERED_ROUTES.length * LOCALES.length * VIEWPORTS.length * THEMES.length)} tests`,
);

for (const route of ORDERED_ROUTES) {
  for (const locale of LOCALES) {
    for (const viewport of VIEWPORTS) {
      for (const theme of THEMES) {
        test(`${pathFor(route, locale)} (${locale}, ${viewport.label}, ${theme})`, async ({ page }, testInfo) => {
          // This spec sets its own exact viewport per test (the whole
          // point of the sweep), so running it under both Playwright
          // projects (phone/desktop, playwright.config.ts) would just
          // execute every one of the combinations below twice for no
          // new information — pinned to one project the same way
          // helpers.spec.ts pins its own viewport-specific assertions.
          test.skip(testInfo.project.name !== "desktop", "viewport is set explicitly per test below");
          await page.emulateMedia({ colorScheme: theme });
          await page.setViewportSize(viewport);
          await gotoRoute(page, route, locale);
          await expect(page.locator("body")).toBeVisible();
          await expectNoHorizontalPageScroll(page);
          if (viewport.width !== 1440) {
            // Touch targets are a phone-width concern (helpers.spec.ts's
            // own `test.skip` for the same reason); checking it at 1440
            // too would just restate public-shell.spec.ts's desktop
            // assertions for every route for no new information.
            await expectTouchTargets(page);
          }
        });
      }
    }
  }
}

// The privacy policy's tables (v1-19 WP02 scroll box, v1-73 phone cards). At 1440 px each table sits in its rounded
// box and fits it; at 360 and 390 px each row is a stacked card. At every width each table and every cell end on screen
// and inside the table's box, and nothing scrolls sideways, in the box or the page. The card details (labels, roles,
// JS off) are checked in e2e/design/interactions/legal.spec.ts. Only the privacy pages carry tables.
for (const locale of LOCALES) {
  for (const viewport of VIEWPORTS) {
    test(`/privacy tables fit without sideways scroll (${locale}, ${viewport.label})`, async ({ page }, testInfo) => {
      // Sets its own viewport per test, so both projects would run the same case: desktop runs it, phone skips.
      test.skip(testInfo.project.name !== "desktop", "viewport is set explicitly per test below");
      await page.setViewportSize(viewport);
      await page.goto(`/${locale}/privacy`);
      const tables = page.locator("main table");
      await expect(tables.first()).toBeVisible();
      const results = await tables.evaluateAll((nodes) =>
        nodes.map((table) => {
          const box = table.parentElement ?? table;
          const boxRight = box.getBoundingClientRect().right;
          const cellRights = [...table.querySelectorAll("td")].map((cell) => cell.getBoundingClientRect().right);
          return {
            right: Math.max(boxRight, table.getBoundingClientRect().right),
            scrolls: box.scrollWidth > box.clientWidth,
            cellsInBox: cellRights.every((right) => right <= boxRight + 0.5),
          };
        }),
      );
      expect(results.length).toBeGreaterThan(0);
      for (const result of results) {
        expect(result.right).toBeLessThanOrEqual(viewport.width);
        expect(result.scrolls).toBe(false);
        expect(result.cellsInBox).toBe(true);
      }
      await expectNoHorizontalPageScroll(page);
    });
  }
}

// The Sources table (v1-75): at 1440 px it sits in its card; at 360 and 390 px each source is a stacked card. At every
// width every name, type and credit cell ends on screen and nothing scrolls sideways; on a phone no text is cut. The
// source name is a `th scope=row`, so both `th` and `td` of the body are checked. The card details (labels, roles) are
// in e2e/design/interactions/sources.spec.ts.
const sourcesProblems = (page: Page, width: number): Promise<string[]> =>
  page.evaluate((viewport) => {
    const problems: string[] = [];
    const phone = viewport <= 640;
    if (document.documentElement.scrollWidth > viewport) problems.push("the page scrolls sideways");
    const cells = document.querySelectorAll("main tbody th, main tbody td");
    if (cells.length === 0) problems.push("no body cells");
    for (const cell of cells) {
      const text = cell.textContent.slice(0, 30);
      if (cell.getBoundingClientRect().right > viewport) problems.push(`cell off screen: "${text}"`);
      if (phone && cell.scrollWidth > cell.clientWidth) problems.push(`cell clipped: "${text}"`);
    }
    return problems;
  }, width);

for (const locale of LOCALES) {
  for (const viewport of VIEWPORTS) {
    test(`/sources table fits without sideways scroll (${locale}, ${viewport.label})`, async ({ page }, testInfo) => {
      skipWhen(testInfo.project.name !== "desktop", "viewport is set explicitly per test below");
      await page.setViewportSize(viewport);
      await page.goto(`/${locale}/sources`);
      await expect(page.locator("main table")).toBeVisible();
      expect(await sourcesProblems(page, viewport.width)).toEqual([]);
      await expectNoHorizontalPageScroll(page);
    });
  }
}

test.describe("/sources without JavaScript", () => {
  test.use({ javaScriptEnabled: false, viewport: { width: 390, height: 844 } });
  test("the phone cards fit the same", async ({ page }, testInfo) => {
    skipWhen(testInfo.project.name !== "desktop", "viewport is set explicitly by test.use");
    await page.goto("/en/sources");
    await expect(page.locator("main table")).toBeVisible();
    expect(await sourcesProblems(page, 390)).toEqual([]);
  });
});
