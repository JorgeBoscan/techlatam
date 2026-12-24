import { mkdirSync, statSync } from "node:fs";
import { join } from "node:path";

import { expect, type Page, test } from "@playwright/test";

import {
  COUNTRIES_PATH,
  COVERAGE_PATH,
  newerCountries,
  newerCoverage,
  noNumbers,
  numbersOnly,
  serve,
} from "../helpers/live-answers";
import { loadRows, OUT_DIR, type ScreenRow, type ScreenState } from "./lib/rows";
import { skipWhen } from "./lib/skip";

// One test per screen row and state: "<screen> › <state>", so `-g <screen>`
// picks one screen. Evidence goes to out/<screen>/<state>-<width>.png, plus
// <state>-<width>-dark.png. Names carry no timestamp (NFR-008).
// Only the BUILT page is opened here, never a docs/design/pages/*.dc.html.

type Shot = Pick<ScreenRow, "screen" | "route" | "states" | "widths" | "dark">;

async function shoot(page: Page, row: Shot, state: ScreenState, file: string): Promise<void> {
  if (state.reducedMotion === true) {
    await page.emulateMedia({ reducedMotion: "reduce" });
  }
  await page.goto(row.route);
  await page.waitForLoadState("networkidle");
  await page.evaluate(() => document.fonts.ready);
  await state.prepare?.(page);
  const dir = join(OUT_DIR, row.screen);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is out/<screen>, the screen name comes from a rows file.
  mkdirSync(dir, { recursive: true });
  const path = join(dir, file);
  // A fullPage capture resizes the viewport to the page height, which can close an open dialog; a dialog is modal and
  // fills the viewport, so such a state is captured as the viewport instead.
  const dialogOpen = (await page.getByRole("dialog").count()) > 0;
  await page.screenshot({ path, fullPage: !dialogOpen, animations: "disabled" });
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- the path written on the line above.
  expect(statSync(path).size).toBeGreaterThan(0);
  // A full-page capture stretches the sticky header and the bottom tab bar over the page: they are checked on this
  // one, the viewport at the top of the page, which is what a person sees first.
  await page.evaluate(() => {
    window.scrollTo(0, 0);
  });
  await page.screenshot({ path: path.replace(/\.png$/, "-viewport.png"), animations: "disabled" });
}

// Screens built from the design system with no `.dc.html` of their own ("design-system build, no render"): there is
// no render, checklist or reference image to name, so they are not rows (a row must name all three) and are captured
// here only. The consent page (WP02) is one: request ids pick the state (src/lib/api-mock/fixtures/oauth.ts).
const CONSENT_IDS = {
  request: "11111111-1111-4111-8111-111111111111",
  requestLoopback: "22222222-2222-4222-8222-222222222222",
  hostileName: "33333333-3333-4333-8333-333333333333",
  inactive: "44444444-4444-4444-8444-444444444444",
  error: "55555555-5555-4555-8555-555555555555",
  loading: "66666666-6666-4666-8666-666666666666",
  invalid: "99999999-9999-4999-8999-999999999999",
} as const;

const RESET_EMAIL = "ana.sample@example.test";

// The admin session is the mock's "admin" seed, written to storage before a reload (like the Admin rows do).
async function openResetCard(page: Page): Promise<void> {
  await page.evaluate(() => {
    window.localStorage.setItem("tl.e2eRole", "admin");
  });
  await page.reload();
  await page.waitForLoadState("networkidle");
  await page.getByRole("button", { name: `Actions for ${RESET_EMAIL}` }).click();
  await expect(page.getByRole("button", { name: "Reset account" })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

async function openResetDialog(page: Page): Promise<void> {
  await openResetCard(page);
  await page.getByRole("button", { name: "Reset account" }).click();
  await expect(page.getByRole("dialog", { name: `Reset ${RESET_EMAIL}?` })).toBeVisible();
}

/**
 * The Coverage page has no render (DECISIONS 2026-12-05, 404 and 405: built from the Sources, Countries and Country
 * renders and the design system). `answers` are served before the page reloads and `shows` is what proves it drew them.
 */
const coverageState = (
  name: string,
  answers: [string, string][],
  shows?: (page: Page) => Promise<void>,
): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    for (const [path, body] of answers) {
      await serve(page, path, body);
    }
    await page.goto("/en/coverage");
    await shows?.(page);
    await page.evaluate(() => document.fonts.ready);
  },
});

const text = (page: Page, value: string): Promise<void> => expect(page.locator("main")).toContainText(value);

const NO_RENDER: Shot[] = [
  {
    screen: "coverage",
    route: "/en/coverage",
    states: [
      { name: "default" },
      // Both answers newer: the date, the total, a new first company, the countries figures.
      coverageState(
        "live",
        [
          [
            COVERAGE_PATH,
            newerCoverage((f) => {
              f.total_open_jobs += 9;
              f.companies.unshift({ name: "Zephyr Test Co", open_jobs: 99 });
            }),
          ],
          [COUNTRIES_PATH, newerCountries(numbersOnly)],
        ],
        (page) => text(page, "Zephyr Test Co"),
      ),
      // A countries answer with no numbers: the countries stat and card are gone.
      coverageState("liveNoCountries", [[COUNTRIES_PATH, newerCountries(noNumbers)]], async (page) =>
        expect(page.locator("main")).not.toContainText("By country"),
      ),
      // An empty coverage answer: the "No numbers yet" card and the call to action.
      coverageState(
        "liveEmpty",
        [
          [
            COVERAGE_PATH,
            newerCoverage((f) => {
              Object.assign(f, { total_open_jobs: 0, boards: [], companies: [] });
            }),
          ],
        ],
        (page) => text(page, "We're still gathering coverage"),
      ),
    ],
    dark: true,
  },
  ...Object.entries(CONSENT_IDS).map(([name, id]) => ({
    screen: "oauth-consent",
    route: `/en/oauth?request=${id}`,
    states: [{ name }],
    dark: true,
  })),
  {
    // A waitlisted account never reaches the page: the session provider shows the waitlist card in its place.
    screen: "oauth-consent",
    route: `/en/oauth?request=${CONSENT_IDS.request}`,
    states: [
      {
        name: "waitlisted",
        prepare: async (page: Page): Promise<void> => {
          await page.evaluate(() => {
            window.localStorage.setItem("tl.e2eWaitlisted", "1");
          });
          await page.reload();
          await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        },
      },
    ],
    dark: true,
  },
  {
    // Reset account (v0-30): no render shows it, so it is built from the reason dialog and the User actions card.
    screen: "admin-users-reset",
    route: "/en/admin/users",
    states: [
      { name: "card", prepare: (page) => openResetCard(page).then(() => undefined) },
      { name: "dialogEmpty", prepare: openResetDialog },
      {
        name: "dialogTyped",
        prepare: async (page: Page): Promise<void> => {
          await openResetDialog(page);
          await page.getByLabel("Type the email to confirm").fill(RESET_EMAIL);
          await expect(page.getByRole("button", { name: "Reset", exact: true })).toBeEnabled();
        },
      },
      {
        name: "success",
        prepare: async (page: Page): Promise<void> => {
          await openResetDialog(page);
          await page.getByLabel("Type the email to confirm").fill(RESET_EMAIL);
          await page.getByRole("button", { name: "Reset", exact: true }).click();
          await expect(page.getByText(`${RESET_EMAIL} was reset.`)).toBeVisible();
        },
      },
    ],
    dark: true,
  },
];

for (const row of [...(await loadRows()), ...NO_RENDER]) {
  for (const state of row.states) {
    test(`${row.screen} › ${state.name}`, async ({ page }, testInfo) => {
      const width = page.viewportSize()?.width === 390 ? 390 : 1440;
      skipWhen(!(row.widths ?? [390, 1440]).includes(width), `${row.screen} is not checked at ${String(width)}`);
      await shoot(page, row, state, `${state.name}-${String(width)}.png`);
      if (row.dark !== false) {
        // The site follows the system theme by default (web/AGENTS.md), so the
        // dark capture is the same page under a dark colour scheme.
        await page.emulateMedia({ colorScheme: "dark" });
        await shoot(page, row, state, `${state.name}-${String(width)}-dark.png`);
      }
      testInfo.annotations.push({ type: "evidence", description: join("out", row.screen) });
    });
  }
}
