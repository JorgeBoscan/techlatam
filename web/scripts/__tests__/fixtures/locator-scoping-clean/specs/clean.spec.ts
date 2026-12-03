// Fixture for check-e2e-locator-scoping's positive control: a scoped
// locator (never rooted on `page`) with no `.first()`/`.last()`/`.nth()`
// suppressor on a `getByRole`/`getByLabel` call.
import { expect, test } from "@playwright/test";

test("dialog content is scoped to the dialog, not the page", async ({ page }) => {
  await page.goto("/en/today");
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel(/minimum/i)).toBeVisible();
});
