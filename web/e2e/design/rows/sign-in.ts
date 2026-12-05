import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/SignIn.dc.html: the card, plus the shell's phone menu and language menu (the page's two sc-if states).
const row: ScreenRow = {
  screen: "sign-in",
  design: "SignIn.dc.html",
  checklist: "SignIn.md",
  reference: "SignIn.png",
  route: "/en/sign-in",
  states: [
    // The stand-in API always has a signed-in person, so the built page shows its "already signed in" note here.
    { name: "default" },
    {
      // The signed-out card the design draws. With the page's scripts blocked, the browser keeps the static HTML the
      // build prerenders (the card without a session note), which is what a visitor sees before the scripts run.
      name: "signedOut",
      prepare: async (page: Page): Promise<void> => {
        await page.route("**/_next/static/**/*.js", (route) => route.abort());
        await page.reload();
        await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to TechLatam");
        await expect(page.getByRole("status")).toHaveCount(0);
      },
    },
    {
      name: "menuOpen",
      prepare: async (page: Page): Promise<void> => {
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
