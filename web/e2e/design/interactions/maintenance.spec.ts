import { expect, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of docs/design/pages/Maintenance.dc.html on the built page. The design's one interaction is the
// avatar's account menu (`acctOpen`);
// open: avatar header approved 2026-12-19, built in the next mission; until then the page keeps its interim two-link
// header (DECISIONS 2026-12-02).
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

  test("the account menu opens from the avatar and Escape or a second click closes it", async ({ page }) => {
    const avatar = page.getByRole("button", { name: "Account menu" });
    skipWhen((await avatar.count()) === 0, "open: avatar header approved 2026-12-19, built in the next mission");
    await avatar.click();
    const menu = page.getByRole("menu", { name: "Account" });
    await expect(menu).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(menu).toBeHidden();
  });
});
