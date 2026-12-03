// Fixture for check-e2e-locator-scoping's violation control: the exact
// shape of public-shell.spec.ts's pre-fix bug — a role locator picked
// off with `.first()` instead of scoped to the visible landmark. Also
// exercises the variable-bound form (journey/v0-journey.spec.ts's shape:
// the suppressor on a later, separate statement, not chained in the
// same expression).
import { expect, test } from "@playwright/test";

test("header nav links are visible", async ({ page }) => {
  await page.goto("/en");
  const nav = page.getByRole("navigation").first();
  await expect(nav.getByRole("link", { name: "Home" })).toBeVisible();

  const cards = page.getByRole("article");
  await expect(cards.nth(1)).toBeVisible();
});
