import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations } from "../../helpers";
import {
  CONNECT_ROUTE,
  cssColor,
  expectDialogButtonHeight,
  expectFocusTrapped,
  hitArea,
  labelInNameOffenders,
  styleOf,
} from "../rows/connect";

// Interactions and must-match measurements of docs/design/pages/SetupSteps.dc.html on the built dialog
// (the placeholder variant, opened from "Setup steps").
const TABS = [
  ["claudeDesktop", "Claude Desktop", "Request header: Authorization = Bearer YOUR_TOKEN"],
  ["claudeCode", "Claude Code", '--header "Authorization: Bearer YOUR_TOKEN"'],
  ["codex", "ChatGPT / Codex", 'export TECHLATAM_TOKEN="YOUR_TOKEN"'],
  ["cursor", "Cursor", 'export TECHLATAM_TOKEN="YOUR_TOKEN"'],
  ["other", "Other", "Header: Authorization: Bearer YOUR_TOKEN"],
] as const;

// FR-016: these three offer "Sign in (URL only)" (the default here) and "Use a token"; Claude Code and Cursor are token-only.
const WITH_SIGN_IN: ReadonlySet<string> = new Set(["claudeDesktop", "codex", "other"]);

test.beforeEach(async ({ page }) => {
  await page.goto(CONNECT_ROUTE);
  await page.getByTestId("setup-steps-trigger").click();
});

test("opens with the intro, the five assistant tabs and YOUR_TOKEN in every block", async ({ page }) => {
  const dialog = page.getByRole("dialog", { name: "Set up your assistant" });
  // The "Replace YOUR_TOKEN" line belongs to "Use a token"; under the default "Sign in" it is not shown.
  await expect(dialog).not.toContainText("Replace YOUR_TOKEN");
  await dialog.getByTestId("setup-mode-token-claudeDesktop").click();
  await expect(dialog).toContainText("Replace YOUR_TOKEN with your token. Lost it? Revoke it and create a new one.");
  const list = dialog.getByRole("tablist", { name: "Your assistant" });
  await expect(list.getByRole("tab")).toHaveText(TABS.map(([, label]) => label));
  for (const [id, label, placeholder] of TABS) {
    await list.getByRole("tab", { name: label }).click();
    await expect(list.getByRole("tab", { name: label })).toHaveAttribute("aria-selected", "true");
    if (WITH_SIGN_IN.has(id)) await dialog.getByTestId(`setup-mode-token-${id}`).click();
    const panel = dialog.getByRole("tabpanel");
    const text = (await panel.textContent()) ?? "";
    expect(text).toContain(placeholder);
    // No real token can be in the placeholder variant.
    expect(text).not.toMatch(/tl_(mock|pat)_/);
    await expect(panel.getByTestId(`setup-code-${id}`)).toBeVisible();
  }
  await expect(dialog).toContainText('Then ask your assistant: "Read my CV and set my techlatam profile".');
});

test("matches the design's box: 720 wide, padding 28, radius 18, tabs and footer buttons", async ({
  page,
}, testInfo) => {
  const dialog = page.getByRole("dialog");
  const box = await dialog.boundingBox();
  if (testInfo.project.name === "phone") expect(box).toMatchObject({ x: 0, y: 0, width: 390 });
  else expect(box).toMatchObject({ x: 360, y: 72, width: 720 });
  expect(await styleOf(dialog, "row-gap")).toStrictEqual({ "row-gap": "18px" });
  const list = dialog.getByRole("tablist");
  expect((await styleOf(list, "background-color"))["background-color"]).toBe(await cssColor(page, "--color-panel"));
  const active = dialog.getByRole("tab", { selected: true });
  expect((await styleOf(active, "background-color"))["background-color"]).toBe(await cssColor(page, "--color-surface"));
  expect((await styleOf(active, "font-size", "font-weight"))["font-size"]).toBe("13px");
  await dialog.getByTestId("setup-mode-token-claudeDesktop").click();
  const block = dialog.getByTestId("setup-code-claudeDesktop");
  expect(await styleOf(block, "border-top-left-radius", "font-size")).toStrictEqual({
    "border-top-left-radius": "10px",
    "font-size": "13px",
  });
  for (const name of ["Create a token", "Close"]) {
    const button = dialog.getByRole("button", { name, exact: true }).last();
    expectDialogButtonHeight((await button.boundingBox())?.height);
    expect((await hitArea(button)).height).toBeGreaterThanOrEqual(48);
  }
  const buttons = await dialog.getByRole("button", { name: "Close", exact: true }).count();
  // The header's close button and the footer's Close.
  expect(buttons).toBe(2);
});

test("the close button, the Close button and Escape each close it and return the focus to 'Setup steps'", async ({
  page,
}) => {
  const trigger = page.getByTestId("setup-steps-trigger");
  const dialog = page.getByRole("dialog");
  const ways = [
    () => dialog.getByRole("button", { name: "Close", exact: true }).first().click(),
    () => dialog.getByTestId("setup-close").click(),
    () => page.keyboard.press("Escape"),
  ];
  for (const [index, close] of ways.entries()) {
    if (index > 0) await trigger.click();
    await expect(dialog).toBeVisible();
    await close();
    await expect(dialog).toHaveCount(0);
    await expect(trigger).toBeFocused();
  }
});

test("the arrow keys move between the tabs, and an outside click closes the dialog (desktop)", async ({ page }) => {
  const dialog = page.getByRole("dialog");
  const tabs = dialog.getByRole("tablist", { name: "Your assistant" }).getByRole("tab");
  await tabs.first().focus();
  await page.keyboard.press("ArrowRight");
  await expect(tabs.nth(1)).toBeFocused();
  await expect(tabs.nth(1)).toHaveAttribute("aria-selected", "true");
  await page.keyboard.press("ArrowLeft");
  await expect(tabs.first()).toBeFocused();
  // On a phone the dialog is the whole screen: there is no outside to click.
  const viewport = page.viewportSize();
  if ((viewport?.width ?? 0) > 640) {
    await page.waitForFunction(() => document.body.style.pointerEvents === "none");
    await page.evaluate(() => new Promise<void>((resolve) => setTimeout(resolve, 50)));
    await page.mouse.click(viewport?.width ? viewport.width - 8 : 0, 700);
    await expect(dialog).toHaveCount(0);
    await expect(page.getByTestId("setup-steps-trigger")).toBeFocused();
  }
});

test("'Create a token' hands over to the creation dialog, and Cancel there returns to 'Create a token'", async ({
  page,
}) => {
  await page.getByTestId("setup-create-token").click();
  const create = page.getByRole("dialog", { name: "Create a token" });
  await expect(create).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(1);
  await expect(create.getByRole("textbox", { name: "Token name" })).toBeFocused();
  await create.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByTestId("token-create-trigger")).toBeFocused();
});

test("the focus stays inside the dialog while tabbing forward and back", async ({ page }) => {
  await expect(page.getByRole("dialog")).toBeVisible();
  await expectFocusTrapped(page, 12);
});

test("controls are named by their visible text, and no tab state has accessibility violations in either theme", async ({
  page,
}) => {
  expect(await labelInNameOffenders(page.getByRole("dialog"))).toStrictEqual([]);
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    for (const [, label] of TABS) {
      await page.getByRole("tab", { name: label }).click();
      await expectNoAccessibilityViolations(page);
    }
  }
});

test("the dialog is full screen up to 640 px and a 720 px panel from 641 px", async ({ page }) => {
  const dialog = page.getByRole("dialog");
  await page.setViewportSize({ width: 640, height: 900 });
  expect(await dialog.boundingBox()).toMatchObject({ x: 0, y: 0, width: 640 });
  await page.setViewportSize({ width: 1000, height: 900 });
  expect((await dialog.boundingBox())?.width).toBe(720);
});

test("opens on Sign in: the URL to copy, the steps and the note, with no token anywhere (FR-016)", async ({ page }) => {
  const dialog = page.getByRole("dialog", { name: "Set up your assistant" });
  for (const id of WITH_SIGN_IN) {
    const label = TABS.find(([tab]) => tab === id)?.[1] ?? "";
    await dialog.getByRole("tab", { name: label, exact: true }).click();
    await expect(dialog.getByRole("radio", { name: "Sign in (URL only)" })).toBeChecked();
    await expect(dialog.getByTestId(`setup-url-${id}`)).toContainText("/mcp");
    await expect(dialog.getByTestId(`setup-code-${id}`)).toHaveCount(0);
    const text = (await dialog.getByRole("tabpanel").textContent()) ?? "";
    expect(text).toContain("the connection then appears under Your tokens");
    expect(text).not.toContain("YOUR_TOKEN");
  }
});

test("the choice is one segmented control, switches by click and arrow keys, and follows the tab", async ({ page }) => {
  const dialog = page.getByRole("dialog");
  const choice = dialog.getByRole("group", { name: "How to connect" });
  await expect(choice.getByRole("radio")).toHaveCount(2);
  await expect(choice).toContainText("Sign in (URL only)");
  await expect(choice).toContainText("Use a token");
  // The same group look as the assistant row (panel fill, 1 px line, radius 12), with the selected segment on the surface.
  const segments = choice.locator("div");
  expect((await styleOf(segments, "background-color"))["background-color"]).toBe(await cssColor(page, "--color-panel"));
  expect((await styleOf(segments, "border-top-left-radius"))["border-top-left-radius"]).toBe("12px");
  const selected = choice.locator("label", { has: page.getByRole("radio", { checked: true }) });
  expect((await styleOf(selected, "background-color"))["background-color"]).toBe(
    await cssColor(page, "--color-surface"),
  );
  await dialog.getByRole("radio", { name: "Sign in (URL only)" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(dialog.getByRole("radio", { name: "Use a token" })).toBeChecked();
  await expect(dialog.getByTestId("setup-code-claudeDesktop")).toBeVisible();
  await dialog.getByTestId("setup-tab-other").click();
  await expect(dialog.getByRole("radio", { name: "Use a token" })).toBeChecked();
  await dialog.getByTestId("setup-tab-claudeCode").click();
  await expect(dialog.getByRole("radio")).toHaveCount(0);
  await dialog.getByTestId("setup-tab-cursor").click();
  await expect(dialog.getByRole("radio")).toHaveCount(0);
});

test("both options pass the accessibility check in both themes", async ({ page }) => {
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    for (const mode of ["signIn", "token"] as const) {
      await page.getByTestId(`setup-mode-${mode}-claudeDesktop`).click();
      await expectNoAccessibilityViolations(page);
    }
  }
});
