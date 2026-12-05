import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations } from "../../helpers";
import { skipWhen } from "../lib/skip";
import {
  CONNECT_ROUTE,
  cssColor,
  DESIGN_TOKEN_NAME,
  expectDialogButtonHeight,
  expectFocusTrapped,
  hitArea,
  labelInNameOffenders,
  scrimColor,
  styleOf,
} from "../rows/connect";

// Interactions and must-match measurements of docs/design/pages/TokenCreate.dc.html on the built dialog.
test.beforeEach(async ({ page }) => {
  await page.goto(CONNECT_ROUTE);
});

test("opens with the name field focused, and its help text 18 px under the input", async ({ page }) => {
  const trigger = page.getByTestId("token-create-trigger");
  await trigger.click();
  const dialog = page.getByRole("dialog", { name: "Create a token" });
  await expect(dialog).toBeVisible();
  const input = dialog.getByRole("textbox", { name: "Token name" });
  await expect(input).toBeFocused();
  await expect(dialog.getByText("You can use one token for all your assistants")).toBeVisible();
  const [inputBox, helpBox] = [
    await input.boundingBox(),
    await dialog.getByText(/^A token lets an assistant read/).boundingBox(),
  ];
  expect((helpBox?.y ?? 0) - ((inputBox?.y ?? 0) + (inputBox?.height ?? 0))).toBe(18);
  // The input is described by that help text, not only placed near it.
  await expect(input).toHaveAccessibleDescription(/never gives admin access/);
});

test("matches the design's box: 520 wide, padding 28, radius 18, 18 px rhythm, title 24 px, controls", async ({
  page,
}, testInfo) => {
  await page.getByTestId("token-create-trigger").click();
  const dialog = page.getByRole("dialog");
  const box = await dialog.boundingBox();
  const style = await styleOf(dialog, "padding-top", "border-top-left-radius", "row-gap", "background-color");
  expect(style["background-color"]).toBe(await cssColor(page, "--color-surface"));
  if (testInfo.project.name === "phone") {
    expect(box).toMatchObject({ x: 0, y: 0, width: 390 });
    expect(style).toMatchObject({ "padding-top": "16px", "border-top-left-radius": "0px", "row-gap": "18px" });
  } else {
    expect(box).toMatchObject({ x: 460, y: 72, width: 520 });
    expect(style).toMatchObject({ "padding-top": "28px", "border-top-left-radius": "18px", "row-gap": "18px" });
  }
  const title = await styleOf(dialog.getByRole("heading"), "font-size", "letter-spacing");
  expect(title["font-size"]).toBe("24px");
  expect(Number.parseFloat(title["letter-spacing"])).toBeCloseTo(-0.24, 1);
  const close = dialog.getByRole("button", { name: "Close" });
  expect((await close.boundingBox())?.width).toBe(44);
  expect((await close.boundingBox())?.height).toBe(44);
  expect((await styleOf(close, "border-top-left-radius"))["border-top-left-radius"]).toBe("10px");
  const input = dialog.getByRole("textbox");
  expect(await styleOf(input, "min-height", "border-top-left-radius", "font-size")).toStrictEqual({
    "min-height": "46px",
    "border-top-left-radius": "10px",
    "font-size": "15px",
  });
  const label = await styleOf(dialog.locator("label"), "font-size", "font-weight");
  expect(label).toStrictEqual({ "font-size": "13px", "font-weight": "600" });
  for (const name of ["Cancel", "Create token"]) {
    const button = dialog.getByRole("button", { name });
    expectDialogButtonHeight((await button.boundingBox())?.height);
    expect(await styleOf(button, "border-top-left-radius", "font-size", "font-weight")).toStrictEqual({
      "border-top-left-radius": "12px",
      "font-size": "15px",
      "font-weight": "600",
    });
    expect((await hitArea(button)).height).toBeGreaterThanOrEqual(48);
  }
  expect(
    (await styleOf(dialog.getByRole("button", { name: "Create token" }), "background-color"))["background-color"],
  ).toBe(await cssColor(page, "--color-accent"));
});

test("the scrim is the design's: 45% ink in light, 60% black in dark", async ({ page }) => {
  await page.getByTestId("token-create-trigger").click();
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(await scrimColor(page)).toBe("rgba(20, 22, 26, 0.45)");
  expect(await scrimColor(page)).toBe(await cssColor(page, "--color-scrim"));
  await page.emulateMedia({ colorScheme: "dark" });
  expect(await scrimColor(page)).toBe("rgba(0, 0, 0, 0.6)");
  expect(await scrimColor(page)).toBe(await cssColor(page, "--color-scrim"));
});

test("Cancel, the close button and Escape each close it and put the focus back on 'Create a token'", async ({
  page,
}) => {
  const trigger = page.getByTestId("token-create-trigger");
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
    await expect(trigger).toBeFocused();
  }
});

test("an outside click closes the naming step too (only the shown token is protected)", async ({ page }) => {
  // On a phone the dialog is the whole screen: there is no outside.
  skipWhen((page.viewportSize()?.width ?? 0) <= 640, "full-screen dialog has no outside");
  await page.getByTestId("token-create-trigger").click();
  await expect(page.getByRole("textbox", { name: "Token name" })).toBeFocused();
  // Radix arms its outside-click listener a tick after opening: click until it is armed.
  await expect(async () => {
    await page.mouse.click(700, 880);
    await expect(page.getByRole("dialog")).toHaveCount(0, { timeout: 500 });
  }).toPass();
});

test("the focus stays inside the dialog while tabbing forward and back", async ({ page }) => {
  await page.getByTestId("token-create-trigger").click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await expectFocusTrapped(page, 8);
});

test("an empty name shows the error, tied to the input, and creates nothing", async ({ page }) => {
  await page.getByTestId("token-create-trigger").click();
  await page.getByTestId("token-submit").click();
  const dialog = page.getByRole("dialog", { name: "Create a token" });
  await expect(dialog.getByRole("alert")).toHaveText(/Give the token a name/);
  const input = dialog.getByRole("textbox");
  await expect(input).toHaveAttribute("aria-invalid", "true");
  await expect(input).toHaveAccessibleDescription(/never gives admin access.*Give the token a name/);
  await expect(page.getByTestId("token-value")).toHaveCount(0);
});

test("Create token with the design's name shows the token dialog", async ({ page }) => {
  await page.getByTestId("token-create-trigger").click();
  await page.getByRole("textbox", { name: "Token name" }).fill(DESIGN_TOKEN_NAME);
  await page.getByRole("button", { name: "Create token" }).click();
  await expect(page.getByRole("dialog", { name: "Copy your token" })).toBeVisible();
  await expect(page.getByText(`Your new token: ${DESIGN_TOKEN_NAME}`)).toBeVisible();
});

test("while the request is in flight the button is aria-disabled, keeps the focus and cannot create a second token", async ({
  page,
}) => {
  // A paused page clock holds the mock API's timer, so the request stays pending until the clock runs.
  await expect(page.locator("#tokens tbody tr")).toHaveCount(2);
  await page.clock.install({ time: 0 });
  await page.clock.pauseAt(1000);
  await page.getByTestId("token-create-trigger").click();
  await page.getByRole("textbox", { name: "Token name" }).fill("only one");
  const submit = page.getByTestId("token-submit");
  await submit.focus();
  await page.keyboard.press("Enter");
  // 1 ms is enough for the query library's own zero-delay notification, not for the mock API's 10 ms.
  await page.clock.runFor(1);
  await expect(submit).toHaveAttribute("aria-disabled", "true");
  await expect(submit).not.toHaveAttribute("disabled", /.*/);
  await expect(submit).toBeFocused();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Enter");
  await page.clock.runFor(2000);
  await expect(page.getByTestId("token-value")).toBeVisible();
  await page.getByTestId("token-confirm").click();
  await expect(page.locator("#tokens tbody tr", { hasText: "only one" })).toHaveCount(1);
});

test("controls are named by their visible text, and there are no accessibility violations in both themes", async ({
  page,
}) => {
  await page.getByTestId("token-create-trigger").click();
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(await labelInNameOffenders(page.getByRole("dialog"))).toStrictEqual([]);
  await expectNoAccessibilityViolations(page);
  await page.emulateMedia({ colorScheme: "dark" });
  await expectNoAccessibilityViolations(page);
});
