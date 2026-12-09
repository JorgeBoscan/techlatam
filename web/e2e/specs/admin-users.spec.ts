// Users and waitlist (v0-25): an admin finds an account by typing part of its email, bans it with a reason and unbans
// it; a user gets the not-found page; a banned account sees the suspended notice. At phone and desktop size (the two
// projects in playwright.config.ts), never scrolling the page sideways. The session is the mock's "admin" seed, picked
// before the first load the way admin.spec.ts does it; `tl.e2eSuspended` makes the stand-in answer GET /v1/me with 403
// `account_suspended`. Measurements and states against the render: web/e2e/design/.
import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll } from "../helpers";

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, E2E_ROLE_STORAGE_KEY);
});

test("an admin sees the table, the tabs and the nav, and the page does not scroll sideways", async ({ page }) => {
  await page.goto("/en/admin/users");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Users and waitlist" })).toBeVisible();
  await expect(main.getByRole("table", { name: "Users" })).toBeVisible();
  await expect(main.getByRole("button", { name: "Banned" })).toBeVisible();
  await expect(main.getByRole("link", { name: "Users and waitlist" })).toHaveAttribute("aria-current", "page");
  await expect(main.getByText(/user cap|let in|^pause$|revoke all|two-factor/i)).toHaveCount(0);
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
});

test("search by email, pick a suggestion, ban it with a reason, then unban it", async ({ page }) => {
  await page.goto("/en/admin/users");
  const search = page.getByRole("combobox", { name: "Search by email" });
  await search.fill("val");
  await expect(page.getByRole("option", { name: "valentina.rojas@example.test" })).toBeVisible();
  await expectNoHorizontalPageScroll(page);
  await search.press("ArrowDown");
  await search.press("Enter");
  await expect(page.getByRole("cell", { name: "valentina.rojas@example.test", exact: true })).toBeVisible();
  await expect(page.getByRole("row")).toHaveCount(2);

  const actions = page.getByRole("button", { name: "Actions for valentina.rojas@example.test" });
  const card = page.getByRole("region", { name: "User actions" });
  await expect(card).toHaveCount(0); // nothing is picked yet
  await actions.click();
  await expect(actions).toHaveAttribute("aria-pressed", "true");
  await expect(card.getByText("valentina.rojas@example.test")).toBeVisible();
  await expect(card.getByRole("heading", { name: "User actions" })).toBeFocused(); // announced, and in view on a phone
  await expectNoHorizontalPageScroll(page);
  await card.getByRole("button", { name: "Ban" }).click();
  const dialog = page.getByRole("dialog", { name: "Ban this account?" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("textbox")).toBeFocused();
  await expectNoHorizontalPageScroll(page);
  await dialog.getByRole("textbox").fill("scraping the service");
  await dialog.getByRole("button", { name: "Ban", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("valentina.rojas@example.test is banned.")).toBeVisible();
  await expect(page.getByRole("row", { name: /valentina\.rojas/ })).toContainText("Banned");
  await expect(card.getByRole("button", { name: "Unban" })).toBeFocused(); // the card reflects the new state

  await card.getByRole("button", { name: "Unban" }).click();
  await page.getByRole("dialog").getByRole("textbox").fill("mistake");
  await page.getByRole("dialog").getByRole("button", { name: "Unban", exact: true }).click();
  await expect(page.getByText("valentina.rojas@example.test is banned.")).toHaveCount(0); // nothing was sent
  await expectNoHorizontalPageScroll(page);
});

test("the list grows on scroll, with no Load more button, and says how many users are shown", async ({ page }) => {
  await page.goto("/en/admin/users");
  const table = page.getByRole("table", { name: "Users" });
  await expect(page.getByRole("button", { name: /load more/i })).toHaveCount(0);
  // The first page holds 8 of the 12 and the sentinel sits under it: it is near the viewport at once on a tall
  // screen, and one wheel turn away on a short one. Either way the second page arrives without a click.
  await page.mouse.wheel(0, 4000);
  await expect(table.getByRole("row")).toHaveCount(13);
  await expect(page.getByText("Showing 12 users")).toHaveAttribute("aria-live", "polite");
  await expect(page.getByRole("button", { name: /load more/i })).toHaveCount(0);
  await expectNoHorizontalPageScroll(page);
});

test("a Ban or Unban with no reason says so under the field and sends nothing", async ({ page }) => {
  await page.goto("/en/admin/users");
  await page.getByRole("button", { name: "Actions for valentina.rojas@example.test" }).click();
  await page.getByRole("region", { name: "User actions" }).getByRole("button", { name: "Ban" }).click();
  const dialog = page.getByRole("dialog", { name: "Ban this account?" });
  const field = dialog.getByRole("textbox");
  await dialog.getByRole("button", { name: "Ban", exact: true }).click();
  await expect(dialog.getByText("Enter a reason")).toBeVisible();
  await expect(field).toHaveAttribute("aria-invalid", "true");
  await expect(field).toBeFocused();
  await expect(page.getByText("valentina.rojas@example.test is banned.")).toHaveCount(0); // nothing was sent
  await expectNoHorizontalPageScroll(page);
  await field.fill("x");
  await expect(dialog.getByText("Enter a reason")).toHaveCount(0);
});

test("a user gets the not-found page, never the list", async ({ page }) => {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "user");
  }, E2E_ROLE_STORAGE_KEY);
  await page.goto("/en/admin/users");
  await expect(page.getByRole("heading", { name: "This page does not exist" })).toBeVisible();
  await expect(page.getByRole("table")).toHaveCount(0);
  await expectNoHorizontalPageScroll(page);
});

test("a banned account sees the suspended notice and no signed-in page", async ({ page }) => {
  await page.addInitScript(() => {
    window.localStorage.setItem("tl.e2eSuspended", "1");
  });
  await page.goto("/en/today");
  await expect(page.getByRole("heading", { level: 1, name: "This account is suspended" })).toBeVisible();
  await expect(page.getByRole("main").getByRole("link", { name: "hola@techlatam.dev" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Admin" })).toHaveCount(0);
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
});

test("the search field is 265 px wide, as the render's default input, and an email stays on one line", async ({
  page,
}) => {
  await page.goto("/en/admin/users");
  const main = page.getByRole("main");
  const box = await main.getByRole("combobox", { name: "Search by email" }).boundingBox();
  expect(box?.width).toBeGreaterThanOrEqual(263);
  expect(box?.width).toBeLessThanOrEqual(267);
  // The render's email cell has no break rule: the table scrolls inside its card instead of wrapping the address.
  const lines = await main.getByRole("cell", { name: "valentina.rojas@example.test", exact: true }).evaluate((cell) => {
    // The text's own line boxes (the cell is as tall as the Actions button next to it, so its height says nothing).
    const range = document.createRange();
    range.selectNodeContents(cell);
    return new Set([...range.getClientRects()].map((rect) => Math.round(rect.top))).size;
  });
  expect(lines).toBe(1);
  await expectNoHorizontalPageScroll(page);
});
