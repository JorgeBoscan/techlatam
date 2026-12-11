import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AdminUsers.dc.html: the Users page with what v1-01 adds to it, built from the render's own pieces
// (its tab buttons for the created-today filter, its status pill for "AI granted", the page buttons of the User actions
// card, and the reason dialog's frame for Grant / Revoke). The admin session is the mock's "admin" seed.
const ROLE_KEY = "tl.e2eRole";

async function openUsers(page: Page): Promise<void> {
  await page.goto("/en/admin/users");
  await page.evaluate((key) => {
    window.localStorage.setItem(key, "admin");
  }, ROLE_KEY);
  await page.reload();
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("table", { name: "Users" })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

async function openGrantDialog(page: Page, email: string, button: string): Promise<void> {
  await openUsers(page);
  await page.getByRole("button", { name: `Actions for ${email}` }).click();
  await page.getByRole("button", { name: button }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
}

const row: ScreenRow = {
  screen: "admin-users-grant",
  design: "AdminUsers.dc.html",
  checklist: "AdminUsers.md",
  reference: "AdminUsers.png",
  route: "/en/admin/users",
  states: [
    // The "AI granted" pill on one row, the created-today button beside the tabs.
    { name: "default", prepare: openUsers },
    {
      name: "filter-on",
      prepare: async (page: Page): Promise<void> => {
        await openUsers(page);
        await page.getByRole("button", { name: "Created today" }).click();
        await expect(page.getByRole("row")).toHaveCount(3);
      },
    },
    {
      name: "card-grant",
      prepare: async (page: Page): Promise<void> => {
        await openUsers(page);
        await page.getByRole("button", { name: "Actions for valentina.rojas@example.test" }).click();
        await expect(page.getByRole("button", { name: "Grant AI access" })).toBeVisible();
      },
    },
    {
      name: "dialog-grant",
      prepare: (page: Page) => openGrantDialog(page, "valentina.rojas@example.test", "Grant AI access"),
    },
    {
      name: "dialog-revoke",
      prepare: (page: Page) => openGrantDialog(page, "andres.perez@example.test", "Revoke AI access"),
    },
  ],
};

export default row;
