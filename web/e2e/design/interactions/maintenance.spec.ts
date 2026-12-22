import { expect, test } from "@playwright/test";

import { seedSavedSignIn } from "../rows/maintenance";

// Interactions of docs/design/pages/Maintenance.dc.html on the built page. The design's one interaction is the
// avatar's account menu (`acctOpen`), shown for a browser with a saved sign-in (v1-44; DECISIONS 2026-12-20).
test.describe("maintenance", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/en/maintenance");
  });

  test("shows no footer and none of the navigation that does nothing while paused", async ({ page }) => {
    await expect(page.locator("footer")).toHaveCount(0);
    for (const name of ["Countries", "How it works", "Connect your AI", "FAQ"]) {
      await expect(page.getByRole("link", { name, exact: true })).toHaveCount(0);
    }
  });

  test("the questions line is plain muted text, as the design draws it: the address is not a link", async ({
    page,
  }) => {
    const line = page.getByText("Questions: hola@techlatam.dev");
    await expect(line).toBeVisible();
    await expect(line.getByRole("link")).toHaveCount(0);
  });

  test.describe("signed in", () => {
    test.beforeEach(async ({ page }) => {
      await seedSavedSignIn(page, "user");
    });

    test("the account menu opens from the avatar, Escape closes it, a second click closes it", async ({ page }) => {
      const avatar = page.getByRole("button", { name: /Account menu/ });
      const menu = page.getByRole("menu", { name: "Account" });
      await avatar.click();
      await expect(menu).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(menu).toBeHidden();
      await avatar.click();
      await expect(menu).toBeVisible();
      await avatar.click();
      await expect(menu).toBeHidden();
    });

    test("the menu's rows are Settings, Privacy center and Sign out: no FAQ, no name or email line", async ({
      page,
    }) => {
      await page.getByRole("button", { name: /Account menu/ }).click();
      const menu = page.getByRole("menu", { name: "Account" });
      await expect(menu.getByRole("menuitem")).toHaveText(["Settings", "Privacy center", "Sign out"]);
      // Any other text in the menu (a name line, say) fails this.
      await expect(menu).toHaveText(/^\s*Settings\s*Privacy center\s*Sign out\s*$/);
      await expect(menu.getByText(/FAQ|@/)).toHaveCount(0);
      await expect(menu.getByRole("menuitem").first()).toHaveAttribute("href", "/en/settings");
    });
  });

  test("a visitor without a saved sign-in sees Sign in and no avatar", async ({ page }) => {
    await expect(page.getByRole("link", { name: "Sign in" })).toHaveAttribute("href", "/en/sign-in");
    await expect(page.getByRole("button", { name: /Account menu/ })).toHaveCount(0);
  });
});
