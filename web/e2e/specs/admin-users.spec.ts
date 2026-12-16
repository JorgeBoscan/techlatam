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
  await expect(main.getByText(/user cap|^pause$|revoke all|two-factor/i)).toHaveCount(0);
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
  // The stand-in has no hosted session: it goes straight to the account-suspended page (v0-38).
  await expect(page).toHaveURL(/\/en\/account-suspended$/);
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

// Reset account (v0-30): no render shows it, so it is the reason dialog's frame with an email field. Another account
// ends in the page's status line; the admin's own account lands on onboarding.
test("reset another account: the dialog is accessible, holds focus, and the button waits for the exact email", async ({
  page,
}) => {
  const email = "ana.sample@example.test";
  await page.goto("/en/admin/users");
  await page.getByRole("button", { name: `Actions for ${email}` }).click();
  const card = page.getByRole("region", { name: "User actions" });
  const trigger = card.getByRole("button", { name: "Reset account" });
  await trigger.click();

  const dialog = page.getByRole("dialog", { name: `Reset ${email}?` });
  const input = dialog.getByLabel("Type the email to confirm");
  const reset = dialog.getByRole("button", { name: "Reset", exact: true });
  await expect(input).toBeFocused();
  await expect(reset).toBeDisabled();
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);

  for (let i = 0; i < 6; i += 1) {
    await page.keyboard.press("Tab");
    await expect(dialog.locator(":focus")).toHaveCount(1); // Tab never leaves the dialog
  }

  await input.fill(email.toUpperCase());
  await expect(reset).toBeDisabled();
  await input.fill(email);
  await expect(reset).toBeEnabled();
  await expectNoAccessibilityViolations(page);

  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();

  await trigger.click();
  await dialog.getByLabel("Type the email to confirm").fill(email);
  await dialog.getByRole("button", { name: "Reset", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText(`${email} was reset.`)).toBeVisible();
  await expect(page).toHaveURL(/\/en\/admin\/users/);
});

test("reset the admin's own account: the admin lands on onboarding and stays signed in", async ({ page }, testInfo) => {
  const email = "admin.sample@example.test";
  await page.goto("/en/admin/users");
  // Mock mode stores no refresh token of its own; seed one (the real key, src/lib/auth/stored-session.ts) to prove the
  // reset never touches it. It is inert here: only real mode reads it.
  await page.evaluate(() => {
    window.localStorage.setItem("techlatam.refresh_token", "e2e-refresh-token");
  });
  await page.getByRole("button", { name: `Actions for ${email}` }).click();
  await page.getByRole("region", { name: "User actions" }).getByRole("button", { name: "Reset account" }).click();
  const dialog = page.getByRole("dialog", { name: `Reset ${email}?` });
  await dialog.getByLabel("Type the email to confirm").fill(email);
  await dialog.getByRole("button", { name: "Reset", exact: true }).click();
  await page.waitForURL((url) => url.pathname.startsWith("/en/onboarding"));
  expect(new URL(page.url()).pathname).toMatch(/^\/en\/onboarding/);

  // Still signed in: nothing sends the admin to sign-in within a short wait, the signed-in app shell is there, and the
  // refresh token is untouched. (The mock admin keeps a profile, so onboarding may move on to Today: also signed in.)
  await expect(page.waitForURL(/\/sign-in/, { timeout: 1500 })).rejects.toThrow(); // no sign-in redirect arrives
  expect(new URL(page.url()).pathname).not.toContain("/sign-in");
  // The signed-in header's menu button: the avatar ("<initial> — Account menu") on desktop, the header's exact "Open
  // menu" on phone (exact, so the bottom nav's "Menu — Open menu" doesn't match).
  const headerMenu =
    testInfo.project.name === "phone"
      ? page.getByRole("button", { name: "Open menu", exact: true })
      : page.getByRole("button", { name: "Account menu" });
  await expect(headerMenu).toBeVisible();
  expect(await page.evaluate(() => window.localStorage.getItem("techlatam.refresh_token"))).toBe("e2e-refresh-token");
});

test("the reset dialog's title breaks inside a long email, so the close button stays inside the dialog", async ({
  page,
}) => {
  const email = "valentina.rojas@example.test"; // as long as any email in the mock list, and not waitlisted (those have Let in, not Actions)
  await page.goto("/en/admin/users");
  await page.getByRole("button", { name: `Actions for ${email}` }).click();
  await page.getByRole("region", { name: "User actions" }).getByRole("button", { name: "Reset account" }).click();
  const dialog = page.getByRole("dialog", { name: `Reset ${email}?` });
  await expect(dialog).toBeVisible();

  const viewport = page.viewportSize()?.width ?? 0;
  const close = await dialog.getByRole("button", { name: "Close" }).boundingBox();
  const frame = await dialog.boundingBox();
  expect(close).not.toBeNull();
  expect(frame).not.toBeNull();
  // Fully inside the viewport and inside the dialog's own padding, not pushed to or past its edge.
  expect(close?.x ?? -1).toBeGreaterThanOrEqual(0);
  expect((close?.x ?? viewport) + (close?.width ?? viewport)).toBeLessThanOrEqual(viewport);
  expect((close?.x ?? 0) + (close?.width ?? 0)).toBeLessThanOrEqual((frame?.x ?? 0) + (frame?.width ?? 0) - 12);
  const widths = await dialog.evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
  expect(widths.scroll).toBe(widths.client);
});

// AI access (v1-01): the "AI granted" marker, the created-today filter and the Grant / Revoke dialog.
test("the marker shows on a granted account, and the created-today filter narrows the list", async ({ page }) => {
  await page.goto("/en/admin/users");
  const main = page.getByRole("main");
  const granted = main.getByRole("row").filter({ hasText: "andres.perez@example.test" });
  await expect(granted.getByText("AI granted")).toBeVisible();
  await expect(
    main.getByRole("row").filter({ hasText: "valentina.rojas@example.test" }).getByText("AI granted"),
  ).toHaveCount(0);

  const filter = main.getByRole("group", { name: "Other filters" }).getByRole("button", { name: "Created today" });
  await filter.click();
  await expect(filter).toHaveAttribute("aria-pressed", "true");
  await expect(main.getByRole("row")).toHaveCount(3); // the header and the two accounts created today
  await expect(main.getByRole("cell", { name: "tomas.castro@example.test", exact: true })).toBeVisible();
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);

  await filter.click();
  await expect(filter).toHaveAttribute("aria-pressed", "false");
  await expect(main.getByRole("cell", { name: "valentina.rojas@example.test", exact: true })).toBeVisible();
});

test("the burst link opens the page with the filter already on", async ({ page }) => {
  await page.goto("/en/admin/users?created=today");
  const main = page.getByRole("main");
  await expect(main.getByRole("button", { name: "Created today" })).toHaveAttribute("aria-pressed", "true");
  await expect(main.getByRole("row")).toHaveCount(3);
});

test("grant AI access with a note, see the marker, then revoke it", async ({ page }) => {
  await page.goto("/en/admin/users");
  const main = page.getByRole("main");
  const email = "valentina.rojas@example.test";
  await main.getByRole("button", { name: `Actions for ${email}` }).click();
  await main.getByRole("button", { name: "Grant AI access" }).click();

  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: `Grant AI access to ${email}?` })).toBeVisible();
  await dialog.getByRole("textbox").fill("vouched for by a partner");
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);
  await dialog.getByRole("button", { name: "Grant", exact: true }).click();

  await expect(dialog).toHaveCount(0);
  await expect(main.getByRole("row").filter({ hasText: email }).getByText("AI granted")).toBeVisible();
  await expect(main.getByText(`${email} can now run the AI ranking.`)).toBeVisible();

  await main.getByRole("button", { name: "Revoke AI access" }).click();
  await expect(
    page.getByRole("dialog").getByRole("heading", { name: `Revoke AI access from ${email}?` }),
  ).toBeVisible();
  await page.getByRole("dialog").getByRole("button", { name: "Revoke", exact: true }).click();
  await expect(main.getByRole("row").filter({ hasText: email }).getByText("AI granted")).toHaveCount(0);
  await expect(main.getByText(`${email} no longer has AI access granted.`)).toBeVisible();
});
