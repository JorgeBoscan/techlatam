import { mkdirSync, statSync } from "node:fs";
import { join } from "node:path";

import { expect, type Page, test } from "@playwright/test";

import { loadRows, OUT_DIR, type ScreenRow, type ScreenState } from "./lib/rows";
import { skipWhen } from "./lib/skip";

// One test per screen row and state: "<screen> › <state>", so `-g <screen>`
// picks one screen. Evidence goes to out/<screen>/<state>-<width>.png, plus
// <state>-<width>-dark.png. Names carry no timestamp (NFR-008).
// Only the BUILT page is opened here, never a docs/design/pages/*.dc.html.

async function shoot(page: Page, row: ScreenRow, state: ScreenState, file: string): Promise<void> {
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
  await page.screenshot({ path, fullPage: true, animations: "disabled" });
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- the path written on the line above.
  expect(statSync(path).size).toBeGreaterThan(0);
}

for (const row of await loadRows()) {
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
