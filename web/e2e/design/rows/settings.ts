import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/Settings.dc.html. The design's own states are the header's account menu (`acctOpen`, desktop) and
// the phone menu (`menuOpen`, the shell's); the content has no <sc-if> state. Built on top of it: the page the
// deletion lands on. The data rights and the delete confirmation are on the Privacy center (privacy.ts).
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

const row: ScreenRow = {
  screen: "settings",
  design: "Settings.dc.html",
  checklist: "Settings.md",
  reference: "Settings.png",
  route: "/en/settings",
  states: [
    { name: "default" },
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page), "the account menu is the desktop header's; the phone has the menu drawer");
        await page.getByRole("button", { name: /Account menu$/ }).click();
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    {
      // The farewell page the confirmed deletion navigates to; it is a separate route, so this state goes there.
      name: "accountDeleted",
      prepare: async (page: Page): Promise<void> => {
        await page.goto("/en/account-deleted");
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      },
    },
  ],
};

export default row;
