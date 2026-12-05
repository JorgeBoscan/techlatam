import { expect, type Page, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of docs/design/pages/Waitlist.dc.html on the built waitlist card, at 390 and 1440 px. The waitlist is not
// a route: a waitlisted account sees it in place of any app page. The e2e build's stand-in API answers GET /v1/me as
// waitlisted when `localStorage.tl.e2eWaitlisted` is "1" (src/lib/api-mock/index.ts). The card's own controls are the
// two buttons and the sign-out button the design does not show (a waitlisted person needs a way out).
const ROUTE = "/en/today";

function phone(page: Page): boolean {
  return (page.viewportSize()?.width ?? 0) <= 640;
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("tl.e2eWaitlisted", "1");
  });
  await page.goto(ROUTE);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Thanks for signing up");
});

test('"Jobs by country" goes to the countries page', async ({ page }) => {
  await page.getByRole("main").getByRole("link", { name: "Jobs by country", exact: true }).click();
  await expect(page).toHaveURL(/\/en\/countries\/?$/);
});

test('"Sources" goes to the sources page', async ({ page }) => {
  await page.getByRole("main").getByRole("link", { name: "Sources", exact: true }).click();
  await expect(page).toHaveURL(/\/en\/sources\/?$/);
});

test('"Sign out" leaves the waitlist for the landing page', async ({ page }) => {
  await page.getByRole("main").getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page).toHaveURL(/\/en\/?$/);
});

test("the language control switches the card to Spanish", async ({ page }) => {
  if (phone(page)) {
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("combobox", { name: "Language" }).selectOption("es");
  } else {
    await page.getByRole("button", { name: "Language" }).click();
    await page.getByRole("option", { name: "Español" }).click();
  }
  await expect(page).toHaveURL(/\/es\/today\/?$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Gracias por registrarte");
});

test("the phone menu opens and closes over the waitlist", async ({ page }) => {
  skipWhen(!phone(page), "the menu drawer is phone only");
  await page.getByRole("button", { name: "Open menu" }).click();
  const menu = page.getByRole("navigation", { name: "Menu" });
  await expect(menu).toBeVisible();
  await page.getByRole("button", { name: "Close menu" }).first().click();
  await expect(menu).toBeHidden();
});

test("the theme button switches the card between light and dark", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  const card = page.getByRole("main").locator("div.rounded-\\[18px\\]");
  const before = await card.evaluate((e) => getComputedStyle(e).backgroundColor);
  await page.getByRole("button", { name: "Switch light or dark theme" }).first().click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  const after = await card.evaluate((e) => getComputedStyle(e).backgroundColor);
  expect(after).not.toBe(before);
  expect(after).toBe("rgb(24, 30, 40)");
});

// The design's "Your place #N": a 12 px / 700 uppercase accent label over a 40 px display number, gap 6. The stand-in's
// `waitlist_position` is 7.
test('"Your place #N" shows the queue position as the design draws it', async ({ page }) => {
  const place = page.getByRole("main").getByText("Your place", { exact: true });
  const number = page.getByRole("main").getByText("#7", { exact: true });
  await expect(number).toBeVisible();
  const style = await place.evaluate((e) => {
    const s = getComputedStyle(e);
    return {
      size: s.fontSize,
      weight: s.fontWeight,
      upper: s.textTransform,
      spacing: s.letterSpacing,
      colour: s.color,
    };
  });
  expect(style).toMatchObject({ size: "12px", weight: "700", upper: "uppercase", spacing: "0.96px" });
  const big = await number.evaluate((e) => {
    const s = getComputedStyle(e);
    return { size: s.fontSize, weight: s.fontWeight, family: s.fontFamily };
  });
  expect(big).toMatchObject({ size: "40px", weight: "700" });
  expect(big.family).toMatch(/spaceGrotesk/i);
  const gap = await number.evaluate((e) => {
    const label = e.previousElementSibling;
    if (label === null) throw new Error("no label above the number");
    return e.getBoundingClientRect().top - label.getBoundingClientRect().bottom;
  });
  expect(gap).toBeGreaterThanOrEqual(5.5);
  expect(gap).toBeLessThanOrEqual(6.5);
});
