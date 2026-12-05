import { expect, type Locator, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations } from "../../helpers";
import {
  CONNECT_ROUTE,
  contrastRatio,
  cssColor,
  expectDialogButtonHeight,
  expectFocusTrapped,
  hitArea,
  labelInNameOffenders,
  styleOf,
} from "../rows/connect";

// Interactions and must-match measurements of docs/design/pages/TokenRevoke.dc.html on the built dialog.
// The two seeded tokens: "Laptop (never used)" (first row) and "CI pipeline" (second row, has a last-use date).
test.beforeEach(async ({ page }) => {
  await page.goto(CONNECT_ROUTE);
});

const revokeOf = (page: Page, name: string): Locator =>
  page.locator("#tokens tbody tr", { hasText: name }).getByRole("button", { name: /^Revoke / });

test("names the token with its created and last-used dates (or never used) and what revoking does", async ({
  page,
}) => {
  await revokeOf(page, "CI pipeline").click();
  const dialog = page.getByRole("dialog", { name: "Revoke this token?" });
  await expect(dialog.locator("strong")).toHaveText("CI pipeline");
  await expect(dialog).toContainText(/· created Sep 15, 2026 · last used Nov 28, 2026/);
  await expect(dialog).toContainText("Any assistant using this token stops working right away.");
  await expect(dialog).toContainText("Your profile and jobs aren't affected, and you can create a new token any time.");
  await page.keyboard.press("Escape");
  await revokeOf(page, "Laptop").click();
  await expect(dialog).toContainText(/· created Oct 1, 2026 · never used/);
});

test("matches the design's box: 480 wide, padding 28, radius 18, a danger fill on the confirm button", async ({
  page,
}, testInfo) => {
  await revokeOf(page, "CI pipeline").click();
  const dialog = page.getByRole("dialog");
  const box = await dialog.boundingBox();
  if (testInfo.project.name === "phone") expect(box).toMatchObject({ x: 0, y: 0, width: 390 });
  else expect(box).toMatchObject({ x: 480, y: 72, width: 480 });
  expect(await styleOf(dialog, "row-gap", "border-top-left-radius")).toMatchObject({
    "row-gap": "18px",
    "border-top-left-radius": testInfo.project.name === "phone" ? "0px" : "18px",
  });
  expect((await styleOf(dialog.getByRole("heading"), "font-size"))["font-size"]).toBe("24px");
  const close = dialog.getByRole("button", { name: "Close" });
  expect((await close.boundingBox())?.width).toBe(44);
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    const confirm = dialog.getByRole("button", { name: "Revoke token" });
    const style = await styleOf(confirm, "background-color", "color", "border-top-left-radius", "border-top-color");
    expect(style["background-color"]).toBe(await cssColor(page, "--color-danger"));
    expect(style.color).toBe(await cssColor(page, "--color-bg"));
    expect(style["border-top-left-radius"]).toBe("12px");
    expect(contrastRatio(style.color, style["background-color"]), scheme).toBeGreaterThanOrEqual(4.5);
    expectDialogButtonHeight((await confirm.boundingBox())?.height);
    expect((await hitArea(confirm)).height).toBeGreaterThanOrEqual(48);
  }
});

test("Cancel, the close button and Escape revoke nothing and return the focus to that row's Revoke button", async ({
  page,
}) => {
  const trigger = revokeOf(page, "CI pipeline");
  const dialog = page.getByRole("dialog");
  const ways = [
    () => dialog.getByRole("button", { name: "Cancel" }).click(),
    () => dialog.getByRole("button", { name: "Close" }).click(),
    () => page.keyboard.press("Escape"),
  ];
  for (const close of ways) {
    await trigger.click();
    await expect(dialog).toBeVisible();
    await close();
    await expect(dialog).toHaveCount(0);
    await expect(page.locator("#tokens tbody tr")).toHaveCount(2);
    await expect(trigger).toBeFocused();
  }
});

test("Revoke token removes exactly that row and moves the focus to the 'Your tokens' heading", async ({ page }) => {
  await revokeOf(page, "Laptop").click();
  await page.getByRole("button", { name: "Revoke token" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.locator("#tokens tbody tr")).toHaveCount(1);
  await expect(page.getByText("Laptop (never used)")).toHaveCount(0);
  await expect(page.getByText("CI pipeline")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Your tokens" })).toBeFocused();
});

test("while the request is in flight the confirm button is aria-disabled, keeps the focus and revokes once", async ({
  page,
}) => {
  await expect(page.locator("#tokens tbody tr")).toHaveCount(2);
  await page.clock.install({ time: 0 });
  await page.clock.pauseAt(1000);
  await revokeOf(page, "Laptop").click();
  const confirm = page.locator('[data-testid^="token-revoke-confirm-"]');
  await confirm.click();
  // 1 ms is enough for the query library's own zero-delay notification, not for the mock API's 10 ms.
  await page.clock.runFor(1);
  await expect(confirm).toHaveAttribute("aria-disabled", "true");
  await expect(confirm).not.toHaveAttribute("disabled", /.*/);
  await expect(confirm).toBeFocused();
  // aria-disabled is not actionable for Playwright, so send the click event itself, as a second press would.
  await confirm.dispatchEvent("click");
  await page.clock.runFor(2000);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.locator("#tokens tbody tr")).toHaveCount(1);
});

test("the focus stays inside the dialog, the Revoke trigger is named by its text, and there are no violations", async ({
  page,
}) => {
  expect(await labelInNameOffenders(page.locator("#tokens"))).toStrictEqual([]);
  await revokeOf(page, "CI pipeline").click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await expectFocusTrapped(page, 6);
  expect(await labelInNameOffenders(page.getByRole("dialog"))).toStrictEqual([]);
  await expectNoAccessibilityViolations(page);
  await page.emulateMedia({ colorScheme: "dark" });
  await expectNoAccessibilityViolations(page);
});

test("the dialog is full screen up to 640 px and a 480 px panel from 641 px", async ({ page }) => {
  await revokeOf(page, "CI pipeline").click();
  const dialog = page.getByRole("dialog");
  await page.setViewportSize({ width: 640, height: 900 });
  expect(await dialog.boundingBox()).toMatchObject({ x: 0, y: 0, width: 640 });
  await page.setViewportSize({ width: 641, height: 900 });
  expect((await dialog.boundingBox())?.width).toBe(480);
});
