import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// The shell every page shares: docs/design/pages/NotFound.dc.html (the public
// header, drawer and footer, shown here on /en/sources), Main.dc.html (the
// landing's own header, with its 820 px menu) and Today.dc.html (the app
// header, account menu, drawer and bottom tab bar, on /en/today). A state may
// navigate on its own: the row's route is only where every state starts.
const PHONE_MAX = 640;
const LANDING_MAX = 820;

function isPhone(page: Page, max: number): boolean {
  return (page.viewportSize()?.width ?? 0) <= max;
}

async function openApp(page: Page): Promise<void> {
  await page.goto("/en/today");
  await expect(page.getByRole("navigation", { name: /^(Main|Primary)$/ }).first()).toBeAttached();
  await page.waitForLoadState("networkidle");
}

const row: ScreenRow = {
  screen: "shell",
  design: "NotFound.dc.html",
  checklist: "Shell.md",
  reference: "Sources.png",
  route: "/en/sources",
  states: [
    { name: "default" },
    {
      name: "menuOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(!isPhone(page, PHONE_MAX), "the public drawer is phone only");
        await page.getByRole("button", { name: "Open menu" }).click();
        await expect(page.getByRole("dialog", { name: "Menu" })).toBeVisible();
      },
    },
    {
      name: "langOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page, PHONE_MAX), "the language button is desktop only; on a phone it is in the drawer");
        await page.getByRole("button", { name: "Language" }).click();
        await expect(page.getByRole("listbox", { name: "Language" })).toBeVisible();
      },
    },
    {
      name: "landingDefault",
      prepare: async (page: Page): Promise<void> => {
        await page.goto("/en");
        await page.waitForLoadState("networkidle");
      },
    },
    {
      name: "landingMenuOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(!isPhone(page, LANDING_MAX), "the landing menu button shows at 820 px and below");
        await page.goto("/en");
        await page.waitForLoadState("networkidle");
        await page.getByRole("button", { name: "Open menu" }).click();
        await expect(page.getByRole("navigation", { name: "Menu" })).toBeVisible();
      },
    },
    {
      name: "appDefault",
      prepare: openApp,
    },
    {
      name: "appAcctOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page, PHONE_MAX), "the account menu is desktop only; on a phone it is in the drawer");
        await openApp(page);
        await page.getByRole("button", { name: "Account menu" }).click();
        await expect(page.getByRole("menu", { name: "Account" })).toBeVisible();
      },
    },
    {
      name: "appLangOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page, PHONE_MAX), "the language button is desktop only; on a phone it is in the drawer");
        await openApp(page);
        await page.getByRole("button", { name: "Language" }).click();
        await expect(page.getByRole("listbox", { name: "Language" })).toBeVisible();
      },
    },
    {
      name: "appMenuOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(!isPhone(page, PHONE_MAX), "the app drawer is phone only");
        await openApp(page);
        await page.getByRole("banner").getByRole("button", { name: "Open menu" }).click();
        await expect(page.getByRole("dialog", { name: "Menu" })).toBeVisible();
      },
    },
  ],
};

export default row;
