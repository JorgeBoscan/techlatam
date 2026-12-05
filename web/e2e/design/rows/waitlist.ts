import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/Waitlist.dc.html. The waitlist is not a route: the session provider shows it in place of any app
// page for a waitlisted account. The e2e build's stand-in API answers GET /v1/me as waitlisted when
// `localStorage.tl.e2eWaitlisted` is "1" (src/lib/api-mock/index.ts), so each state sets it and reloads.
async function asWaitlisted(page: Page): Promise<void> {
  await page.evaluate(() => {
    localStorage.setItem("tl.e2eWaitlisted", "1");
  });
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Thanks for signing up");
}

const row: ScreenRow = {
  screen: "waitlist",
  design: "Waitlist.dc.html",
  checklist: "Waitlist.md",
  reference: "Waitlist.png",
  route: "/en/today",
  states: [
    { name: "default", prepare: asWaitlisted },
    {
      name: "menuOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen((page.viewportSize()?.width ?? 0) > 640, "the menu drawer is phone only");
        await asWaitlisted(page);
        await page.getByRole("button", { name: "Open menu" }).click();
        await expect(page.getByRole("navigation", { name: "Menu" })).toBeVisible();
      },
    },
    {
      name: "langOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen((page.viewportSize()?.width ?? 0) <= 640, "the language button is desktop only");
        await asWaitlisted(page);
        await page.getByRole("button", { name: "Language" }).click();
        await expect(page.getByRole("option").first()).toBeVisible();
      },
    },
  ],
};

export default row;
