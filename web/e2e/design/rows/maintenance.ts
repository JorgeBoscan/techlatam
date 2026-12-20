import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Maintenance.dc.html: the page and its signed-in header. The header is built from what the browser
// saved at its last sign-in (a refresh token and the display hint), so each signed-in state seeds both before the
// page loads and then reloads (the page makes no request to the API, nothing else is needed).
export async function seedSavedSignIn(page: Page, role: "user" | "admin"): Promise<void> {
  await page.addInitScript((saved) => {
    window.localStorage.setItem("techlatam.refresh_token", "refresh-token");
    window.localStorage.setItem(
      "techlatam.session_hint",
      JSON.stringify({ signedIn: true, initial: "J", role: saved }),
    );
  }, role);
  await page.reload();
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("button", { name: /Account menu/ })).toBeVisible();
}

const row: ScreenRow = {
  screen: "maintenance",
  design: "Maintenance.dc.html",
  checklist: "Maintenance.md",
  reference: "Maintenance.png",
  route: "/en/maintenance",
  states: [
    // Signed out: "Sign in" in place of the avatar (the render draws only the signed-in header).
    { name: "default" },
    { name: "signedIn", prepare: (page: Page) => seedSavedSignIn(page, "user") },
    { name: "admin", prepare: (page: Page) => seedSavedSignIn(page, "admin") },
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        await seedSavedSignIn(page, "user");
        await page.getByRole("button", { name: /Account menu/ }).click();
        await expect(page.getByRole("menu", { name: "Account" })).toBeVisible();
      },
    },
  ],
};

export default row;
