import { expect, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of docs/design/pages/NotFound.dc.html on the built 404.
const ROUTE = "/en/this-page-does-not-exist";

test.beforeEach(async ({ page }) => {
  await page.goto(ROUTE);
});

test('"Go home" goes to /en', async ({ page }) => {
  await page.getByRole("link", { name: "Go home" }).click();
  await expect(page).toHaveURL(/\/en\/?$/);
});

// The design's "Jobs by country" button (WP06 added it).
test('"Jobs by country" goes to the countries page', async ({ page }) => {
  await page.getByRole("link", { name: "Jobs by country" }).click({ timeout: 2000 });
  await expect(page).toHaveURL(/\/en\/countries\/?$/);
});

test("the language menu opens and closes", async ({ page }) => {
  skipWhen((page.viewportSize()?.width ?? 0) <= 640, "the language button is desktop only");
  const trigger = page.getByRole("button", { name: "Language" });
  await trigger.click();
  await expect(page.getByRole("option").first()).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("option")).toHaveCount(0);
});

test("the phone menu opens and closes", async ({ page }) => {
  skipWhen((page.viewportSize()?.width ?? 0) > 640, "the menu drawer is phone only");
  await page.getByRole("button", { name: "Open menu" }).click();
  await expect(page.getByRole("navigation", { name: "Menu" })).toBeVisible();
  await page.getByRole("button", { name: "Close menu" }).click();
  await expect(page.getByRole("navigation", { name: "Menu" })).toBeHidden();
});
