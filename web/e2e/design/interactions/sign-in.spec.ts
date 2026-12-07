import { expect, type Page, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of docs/design/pages/SignIn.dc.html on the built /en/sign-in, at 390 and 1440 px. The page's own
// controls are the Google button and the terms and privacy links; the header and the phone drawer are the shell's
// (checked more fully in shell.spec.ts). The e2e build is the stand-in-API build, where "Continue with Google" is a
// link to Today; starting the real hosted sign-in (redirect with PKCE) is checked by e2e/specs/sign-in.real.spec.ts and
// the unit tests in src/lib/auth, so no spec here may ever contact a sign-in service.
const ROUTE = "/en/sign-in";

function phone(page: Page): boolean {
  return (page.viewportSize()?.width ?? 0) <= 640;
}

test.beforeEach(async ({ page }) => {
  await page.goto(ROUTE);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to techlatam");
});

test("Continue with Google starts sign-in (the stand-in goes to Today)", async ({ page }) => {
  await page.getByRole("main").getByRole("link", { name: "Continue with Google", exact: true }).click();
  await expect(page).toHaveURL(/\/en\/today\/?$/);
});

test("the terms link goes to the terms and the privacy link to the privacy policy", async ({ page }) => {
  await page.getByRole("main").getByRole("link", { name: "terms", exact: true }).click();
  await expect(page).toHaveURL(/\/en\/terms\/?$/);
  await page.goBack();
  await page.getByRole("main").getByRole("link", { name: "privacy policy", exact: true }).click();
  await expect(page).toHaveURL(/\/en\/privacy\/?$/);
});

test("the wordmark goes home and the header Sign in link stays on sign-in", async ({ page }) => {
  await page.getByRole("banner").getByRole("link", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/en\/sign-in\/?$/);
  await page
    .getByRole("banner")
    .getByRole("link", { name: /techlatam/ })
    .first()
    .click();
  await expect(page).toHaveURL(/\/en\/?$/);
});

test("the language control switches the page to Spanish", async ({ page }) => {
  if (phone(page)) {
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("combobox", { name: "Language" }).selectOption("es");
  } else {
    await page.getByRole("button", { name: "Language" }).click();
    await page.getByRole("option", { name: "Español" }).click();
  }
  await expect(page).toHaveURL(/\/es\/sign-in\/?$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Inicia sesión en techlatam");
  await expect(page.getByRole("main").getByRole("link", { name: "Continuar con Google", exact: true })).toBeVisible();
});

test("the phone menu opens, shows the Sign in link and closes", async ({ page }) => {
  skipWhen(!phone(page), "the menu drawer is phone only");
  await page.getByRole("button", { name: "Open menu" }).click();
  const menu = page.getByRole("navigation", { name: "Menu" });
  await expect(menu).toBeVisible();
  await expect(page.getByRole("dialog").getByRole("link", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Close menu" }).first().click();
  await expect(menu).toBeHidden();
});

test("the theme button switches the card between light and dark", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  const card = page.getByRole("main").locator("div.rounded-\\[18px\\]");
  const before = await card.evaluate((e) => getComputedStyle(e).backgroundColor);
  if (phone(page)) {
    await page.getByRole("button", { name: "Switch light or dark theme" }).first().click();
  } else {
    await page.getByRole("button", { name: "Switch light or dark theme" }).click();
  }
  await expect(page.locator("html")).toHaveClass(/dark/);
  const after = await card.evaluate((e) => getComputedStyle(e).backgroundColor);
  expect(after).not.toBe(before);
  expect(after).toBe("rgb(24, 30, 40)");
});
