import { expect, type Page, type Request, test } from "@playwright/test";

import { expectNoAccessibilityViolations } from "../../helpers";
import { skipWhen } from "../lib/skip";
import {
  CONNECT_ROUTE,
  contrastRatio,
  createToken,
  cssColor,
  DESIGN_TOKEN_NAME,
  expectDialogButtonHeight,
  expectFocusTrapped,
  hitArea,
  labelInNameOffenders,
  leaksOf,
  recordConsole,
  recordRequests,
  stubClipboard,
  styleOf,
} from "../rows/connect";

// Interactions and must-match measurements of docs/design/pages/TokenShown.dc.html on the built dialog, and the
// privacy of the token it shows: a personal access token is shown once and kept nowhere.
const TABS = [
  ["claudeDesktop", "Claude Desktop", /Request header: Authorization = Bearer /],
  ["claudeCode", "Claude Code", /claude mcp add --transport http techlatam .*\n\s+--header "Authorization: Bearer /],
  ["codex", "ChatGPT / Codex", /\[mcp_servers\.techlatam\]\nurl = ".*"\nbearer_token_env_var = "TECHLATAM_TOKEN"/],
  ["cursor", "Cursor", /"mcpServers": \{\n\s+"techlatam": \{/],
  ["other", "Other", /Transport: Streamable HTTP\nHeader: Authorization: Bearer /],
] as const;

async function tokenOf(page: Page): Promise<string> {
  return (await page.getByTestId("token-value").textContent()) ?? "";
}

// Console output and page errors from before the token exists until the end of the test (a leak at creation counts).
let consoleLines: string[] = [];
// Every request, from page load through Done and reopen (a leak into a URL, a header or a body counts).
let requests: Request[] = [];

test.beforeEach(async ({ page }) => {
  consoleLines = recordConsole(page);
  requests = recordRequests(page);
  await page.goto(CONNECT_ROUTE);
  await createToken(page);
});

test("has no close button, and Escape leaves it open with the focus inside", async ({ page }) => {
  const dialog = page.getByRole("dialog", { name: "Copy your token" });
  await expect(dialog.getByRole("button", { name: /close|cancel/i })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(dialog).toBeVisible();
  await expect(page.getByTestId("token-value")).toBeVisible();
  expect(await dialog.evaluate((node) => node.contains(document.activeElement))).toBe(true);
});

test("an outside click leaves it open, and the next Tab lands back inside", async ({ page }) => {
  // On a phone the dialog is the whole screen: there is no outside to click.
  skipWhen((page.viewportSize()?.width ?? 0) <= 640, "full-screen dialog has no outside");
  const dialog = page.getByRole("dialog", { name: "Copy your token" });
  // Radix arms its outside-click listener one timer tick after it locks the page: wait that out (observably: the lock is
  // on, then one more tick has run), so the click below is not vacuous.
  await page.waitForFunction(() => document.body.style.pointerEvents === "none");
  await page.evaluate(() => new Promise<void>((resolve) => setTimeout(resolve, 50)));
  await page.mouse.click(700, 880);
  await expect(dialog).toBeVisible();
  await expect(page.getByTestId("token-value")).toBeVisible();
  await page.keyboard.press("Tab");
  expect(await dialog.evaluate((node) => node.contains(document.activeElement))).toBe(true);
});

test("'Done, I copied it' is the last stop of the tab order, and Tab from it wraps to Copy token", async ({ page }) => {
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Done, I copied it" }).focus();
  await page.keyboard.press("Tab");
  await expect(page.getByTestId("token-value-copy")).toBeFocused();
});

test("shows the callout, the token box and the copy button as drawn", async ({ page }, testInfo) => {
  const dialog = page.getByRole("dialog");
  const box = await dialog.boundingBox();
  if (testInfo.project.name === "phone") expect(box).toMatchObject({ x: 0, y: 0, width: 390 });
  else expect(box).toMatchObject({ x: 360, y: 72, width: 720 });

  const callout = page.getByRole("note");
  await expect(callout).toContainText("Copy it now.");
  await expect(callout).toContainText("This is the only time you'll see this token.");
  const calloutStyle = await styleOf(
    callout,
    "background-color",
    "border-top-left-radius",
    "font-size",
    "padding-left",
  );
  expect(calloutStyle["background-color"]).toBe(await cssColor(page, "--color-warning-soft"));
  expect(calloutStyle["border-top-left-radius"]).toBe("10px");
  expect(calloutStyle["font-size"]).toBe("14px");
  expect(calloutStyle["padding-left"]).toBe("14px");

  const token = page.getByTestId("token-value");
  const tokenStyle = await styleOf(token, "background-color", "border-top-left-radius", "font-size", "padding-top");
  expect(tokenStyle["background-color"]).toBe(await cssColor(page, "--color-panel"));
  expect(tokenStyle["border-top-left-radius"]).toBe("10px");
  expect(tokenStyle["font-size"]).toBe("14px");
  expect(tokenStyle["padding-top"]).toBe("12px");
  await expect(page.getByText(`Your new token: ${DESIGN_TOKEN_NAME}`)).toBeVisible();

  const copy = page.getByTestId("token-value-copy");
  expect((await copy.boundingBox())?.height).toBe(46);
  const copyStyle = await styleOf(copy, "background-color", "color", "border-top-left-radius", "font-size");
  expect(copyStyle["background-color"]).toBe(await cssColor(page, "--color-accent"));
  expect(copyStyle.color).toBe(await cssColor(page, "--color-on-accent"));
  expect(copyStyle["border-top-left-radius"]).toBe("10px");
  expect(copyStyle["font-size"]).toBe("14px");
  expect((await hitArea(copy)).height).toBeGreaterThanOrEqual(46);

  const done = dialog.getByRole("button", { name: "Done, I copied it" });
  expectDialogButtonHeight((await done.boundingBox())?.height);
  expect((await styleOf(done, "border-top-left-radius"))["border-top-left-radius"]).toBe("12px");
});

test("the assistant tabs are a segmented row, and each switches the code", async ({ page }) => {
  const dialog = page.getByRole("dialog");
  const list = dialog.getByRole("tablist", { name: "Your assistant" });
  expect(await styleOf(list, "border-top-left-radius", "background-color")).toStrictEqual({
    "border-top-left-radius": "12px",
    "background-color": await cssColor(page, "--color-panel"),
  });
  await expect(list.getByRole("tab")).toHaveText(TABS.map(([, label]) => label));
  const token = await tokenOf(page);
  for (const [id, label, shape] of TABS) {
    const tab = list.getByRole("tab", { name: label });
    await tab.click();
    await expect(tab).toHaveAttribute("aria-selected", "true");
    await expect(list.locator('[aria-selected="true"]')).toHaveCount(1);
    const panel = dialog.getByRole("tabpanel");
    const code = (await panel.getByTestId(`setup-code-${id}`).textContent()) ?? "";
    expect(code).toMatch(shape);
    // Every assistant's block carries the token, in the code or in the environment line under it.
    const envBlock = panel.getByTestId(`setup-env-${id}`);
    const env = (await envBlock.count()) > 0 ? ((await envBlock.textContent()) ?? "") : "";
    expect(code + env).toContain(token);
    expect((await styleOf(tab, "border-top-left-radius"))["border-top-left-radius"]).toBe("8px");
    expect((await tab.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  }
  // The row is a roving tab stop: the arrow keys move between tabs.
  await list.getByRole("tab").first().click();
  await page.keyboard.press("ArrowRight");
  await expect(list.getByRole("tab", { name: "Claude Code" })).toBeFocused();
  await expect(list.getByRole("tab", { name: "Claude Code" })).toHaveAttribute("aria-selected", "true");
});

test("Copy token copies exactly the token, becomes Copied and keeps the keyboard focus", async ({ page }) => {
  // The clipboard is stubbed in a fresh page (the stub is an init script), then the flow is redone.
  const copied = await stubClipboard(page);
  await page.goto(CONNECT_ROUTE);
  await createToken(page);
  const token = await tokenOf(page);
  const copy = page.getByTestId("token-value-copy");
  await copy.focus();
  await page.keyboard.press("Enter");
  await expect(copy).toHaveText("Copied");
  await expect(copy).toBeFocused();
  await expect(page.getByRole("status")).toHaveText("Copied");
  expect(await copied()).toStrictEqual([token]);
  const style = await styleOf(copy, "color", "background-color", "border-top-color");
  expect(style.color).toBe(await cssColor(page, "--color-accent-text"));
  expect(style["background-color"]).toBe("rgba(0, 0, 0, 0)");
  expect(style["border-top-color"]).toBe(await cssColor(page, "--color-border"));
});

test("a refused clipboard selects the token and says how to copy it", async ({ page }) => {
  await page.evaluate(() => {
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: () => Promise.reject(new Error("denied")) },
      configurable: true,
    });
  });
  await page.getByTestId("token-value-copy").click();
  await expect(page.getByTestId("token-value-status")).toContainText("blocked copying");
  expect(await page.evaluate(() => window.getSelection()?.toString())).toBe(await tokenOf(page));
});

test("Done closes it, drops the token everywhere and puts the focus back on 'Create a token'", async ({ page }) => {
  const token = await tokenOf(page);
  // Positive control: while it is shown the token is in the page, and only there; the recorder did see requests.
  expect(requests.length).toBeGreaterThan(0);
  expect(await leaksOf(page, token, consoleLines, requests)).toStrictEqual(["DOM"]);
  await page.getByRole("button", { name: "Done, I copied it" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByTestId("token-create-trigger")).toBeFocused();
  expect(await leaksOf(page, token, consoleLines, requests)).toStrictEqual([]);
  // Opening the dialog again starts a new creation: it never shows the old token again.
  await page.getByTestId("token-create-trigger").click();
  await expect(page.getByRole("dialog", { name: "Create a token" })).toBeVisible();
  expect(await leaksOf(page, token, consoleLines, requests)).toStrictEqual([]);
  await page.keyboard.press("Escape");
  await page.reload();
  expect(await leaksOf(page, token, consoleLines, requests)).toStrictEqual([]);
});

test("the focus stays inside the dialog while tabbing forward and back, and starts on Copy token", async ({ page }) => {
  await expect(page.getByTestId("token-value-copy")).toBeFocused();
  await expectFocusTrapped(page, 12);
});

test("text passes AA in both themes: callout, token, copy button, Copied, tabs, code", async ({ page }) => {
  const dialog = page.getByRole("dialog");
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    const pairs: [string, ReturnType<typeof page.locator>, ReturnType<typeof page.locator> | undefined][] = [
      ["callout", page.getByRole("note"), undefined],
      ["token", page.getByTestId("token-value"), undefined],
      ["copy", page.getByTestId("token-value-copy"), undefined],
      ["code", page.getByTestId("setup-code-claudeDesktop"), undefined],
      ["active tab", dialog.getByRole("tab", { selected: true }), undefined],
      ["muted tab", dialog.getByRole("tab", { selected: false }).first(), dialog.getByRole("tablist")],
    ];
    for (const [name, text, behind] of pairs) {
      const fg = (await styleOf(text, "color")).color;
      const bg = (await styleOf(behind ?? text, "background-color"))["background-color"];
      expect(contrastRatio(fg, bg), `${name} (${scheme})`).toBeGreaterThanOrEqual(4.5);
    }
    // "Copied" sits on the dialog surface in `accent-text`.
    const surface = await cssColor(page, "--color-surface");
    expect(contrastRatio(await cssColor(page, "--color-accent-text"), surface), scheme).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(await cssColor(page, "--color-muted"), surface), scheme).toBeGreaterThanOrEqual(4.5);
  }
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
  await page.setViewportSize({ width: 641, height: 900 });
  expect((await dialog.boundingBox())?.width).toBe(593);
  await page.setViewportSize({ width: 1000, height: 900 });
  expect((await dialog.boundingBox())?.width).toBe(720);
});
