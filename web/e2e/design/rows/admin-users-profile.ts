import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AdminUsers.dc.html: "Open profile (reason required)" in the User actions card (drawn by the
// render), and what no render shows: its reason dialog (the Ban dialog's frame) and the read-only profile card (v1-61).
// The admin session is the mock's "admin" seed; valentina has a profile, ana has none.
const ROLE_KEY = "tl.e2eRole";
const WITH_PROFILE = "valentina.rojas@example.test";
const NO_PROFILE = "ana.sample@example.test";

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

async function pick(page: Page, email: string): Promise<void> {
  await openUsers(page);
  await page.getByRole("button", { name: `Actions for ${email}` }).click();
  await expect(page.getByRole("button", { name: "Open profile (reason required)" })).toBeVisible();
}

async function openDialog(page: Page, email: string): Promise<void> {
  await pick(page, email);
  await page.getByRole("button", { name: "Open profile (reason required)" }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
}

async function openCard(page: Page, email: string): Promise<void> {
  await openDialog(page, email);
  await page.getByRole("dialog").getByRole("textbox").fill("Support email: wrong work modes");
  await page.getByRole("dialog").getByRole("button", { name: "Open profile", exact: true }).click();
  await expect(page.getByRole("region", { name: `Profile: ${email}` })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

const row: ScreenRow = {
  screen: "admin-users-profile",
  design: "AdminUsers.dc.html",
  checklist: "AdminUsers.md",
  reference: "AdminUsers.png",
  route: "/en/admin/users",
  states: [
    { name: "card-open-profile", prepare: (page: Page) => pick(page, WITH_PROFILE) },
    { name: "dialog-profile", prepare: (page: Page) => openDialog(page, WITH_PROFILE) },
    {
      name: "dialog-profile-error",
      prepare: async (page: Page): Promise<void> => {
        await openDialog(page, WITH_PROFILE);
        await page.getByRole("dialog").getByRole("button", { name: "Open profile", exact: true }).click();
        await expect(page.getByRole("dialog").getByText("Enter a reason")).toBeVisible();
      },
    },
    { name: "profile-card", prepare: (page: Page) => openCard(page, WITH_PROFILE) },
    { name: "profile-card-empty", prepare: (page: Page) => openCard(page, NO_PROFILE) },
  ],
};

export default row;
