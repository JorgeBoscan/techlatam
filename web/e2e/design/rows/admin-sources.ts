import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// No render draws the Sources tab (docs/design/checklists/AdminSources.md): it is built from the "Last ingestion run"
// table of docs/design/pages/Admin.dc.html and the buttons and dialog frame of AdminUsers.dc.html. The admin session is
// the mock's "admin" seed; `tl.e2eRerunFail` makes the next re-run a 503 (src/lib/api-mock/admin.ts).
const ROLE_KEY = "tl.e2eRole";
const FAIL_KEY = "tl.e2eRerunFail";
const RERUN = "Re-run Get on Board";

async function openSources(page: Page): Promise<void> {
  await page.goto("/en/admin/sources");
  await page.evaluate((key) => {
    window.localStorage.setItem(key, "admin");
  }, ROLE_KEY);
  await page.reload();
  await page.waitForLoadState("networkidle");
  // Only the layout of the width is visible: the other is display: none and left out of the role tree.
  await expect(page.getByRole("button", { name: RERUN })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

async function openConfirm(page: Page): Promise<void> {
  await openSources(page);
  await page.getByRole("button", { name: RERUN }).click();
  await expect(page.getByRole("dialog", { name: "Re-run Get on Board?" })).toBeVisible();
}

const row: ScreenRow = {
  screen: "admin-sources",
  design: "Admin.dc.html",
  checklist: "AdminSources.md",
  reference: "Admin.png",
  route: "/en/admin/sources",
  states: [
    // Four sources: one cooling down for 4 h, one failed, one ok, one that never ran.
    { name: "default", prepare: openSources },
    { name: "confirm", prepare: openConfirm },
    {
      name: "cooling-down",
      prepare: async (page: Page): Promise<void> => {
        await openConfirm(page);
        await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
        await expect(page.getByRole("dialog")).toHaveCount(0);
        await expect(page.getByRole("button", { name: "Get on Board: Available in 6 h" })).toBeVisible();
      },
    },
    {
      name: "error",
      prepare: async (page: Page): Promise<void> => {
        await openConfirm(page);
        await page.evaluate((key) => {
          window.localStorage.setItem(key, "1");
        }, FAIL_KEY);
        await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
        await expect(page.getByRole("alert")).toHaveText("The re-run could not start. Try again in a few minutes.");
      },
    },
  ],
};

export default row;
