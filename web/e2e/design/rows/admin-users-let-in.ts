import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AdminUsers.dc.html: the waitlisted row draws one accent "Let in" button in place of Actions. The
// confirm dialog has no render; it is the grant dialog's frame (docs/design/checklists/AdminUsers.md, v1-18 rows).
// The admin session is the mock's "admin" seed.
const ROLE_KEY = "tl.e2eRole";
const WAITING = "diego.martinez@example.test";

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

async function openWaitlist(page: Page): Promise<void> {
  await openUsers(page);
  await page.getByRole("button", { name: /^Waitlist \(3\)$/ }).click();
  await expect(page.getByRole("button", { name: /^Let in / })).toHaveCount(3);
}

async function openLetInDialog(page: Page): Promise<void> {
  await openWaitlist(page);
  await page.getByRole("button", { name: `Let in ${WAITING}` }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
}

const row: ScreenRow = {
  screen: "admin-users-let-in",
  design: "AdminUsers.dc.html",
  checklist: "AdminUsers.md",
  reference: "AdminUsers.png",
  route: "/en/admin/users",
  states: [
    // The Waitlist tab: three rows, each with the accent Let in button where the others have Actions.
    { name: "default", prepare: openWaitlist },
    { name: "dialog-let-in", prepare: openLetInDialog },
    {
      name: "after-let-in",
      prepare: async (page: Page): Promise<void> => {
        await openUsers(page);
        await page.getByRole("button", { name: `Let in ${WAITING}` }).click();
        await page.getByRole("dialog").getByRole("button", { name: "Let in", exact: true }).click();
        await expect(page.getByText(`${WAITING} can now sign in.`)).toBeVisible();
        await expect(page.getByRole("button", { name: /^Waitlist \(2\)$/ })).toBeVisible();
      },
    },
  ],
};

export default row;
