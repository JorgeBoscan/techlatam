import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/NotFound.dc.html: the phone menu and the language menu.
const row: ScreenRow = {
  screen: "not-found",
  design: "NotFound.dc.html",
  checklist: "NotFound.md",
  reference: "NotFound.png",
  route: "/en/this-page-does-not-exist",
  states: [
    { name: "default" },
    {
      name: "menuOpen",
      prepare: async (page: Page): Promise<void> => {
        // The drawer exists on the phone only (the source's tl-only-p header).
        skipWhen((page.viewportSize()?.width ?? 0) > 640, "the menu drawer is phone only");
        await page.getByRole("button", { name: "Open menu" }).click();
        await expect(page.getByRole("navigation", { name: "Menu" })).toBeVisible();
      },
    },
    {
      name: "langOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen((page.viewportSize()?.width ?? 0) <= 640, "the language button is desktop only");
        await page.getByRole("button", { name: "Language" }).click();
        await expect(page.getByRole("option").first()).toBeVisible();
      },
    },
  ],
};

export default row;
