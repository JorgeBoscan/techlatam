import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AdminReports.dc.html: the Open tab, and Report detail for the first row. The admin session is the mock's
// "admin" seed, written to storage before the first load (like lib/admin.ts does for the overview).
const ROLE_KEY = "tl.e2eRole";

async function openReports(page: Page): Promise<void> {
  await page.goto("/en/admin/reports");
  await page.evaluate((key) => {
    window.localStorage.setItem(key, "admin");
  }, ROLE_KEY);
  await page.reload();
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("button", { name: "Open (2)" })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

const row: ScreenRow = {
  screen: "admin-reports",
  design: "AdminReports.dc.html",
  checklist: "AdminReports.md",
  reference: "AdminReports.png",
  route: "/en/admin/reports",
  states: [
    { name: "default", prepare: openReports },
    {
      name: "detail",
      prepare: async (page: Page): Promise<void> => {
        await openReports(page);
        await page
          .getByRole("button", { name: /^Open report: / })
          .first()
          .click();
        await expect(page.getByRole("heading", { name: "Report detail" })).toBeVisible();
      },
    },
    {
      name: "resolved",
      prepare: async (page: Page): Promise<void> => {
        await openReports(page);
        await page.getByRole("button", { name: "Resolved" }).click();
        await expect(page.getByRole("row")).toHaveCount(2);
      },
    },
  ],
};

export default row;
