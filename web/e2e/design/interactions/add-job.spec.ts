import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations } from "../../helpers";
import { ADD_JOB_ROUTE, dialogOf, fillRequired } from "../rows/add-job";
import { cssColor, expectDialogButtonHeight, expectFocusTrapped, scrimColor, styleOf } from "../rows/connect";

// Interactions and must-match measurements of docs/design/pages/AddJob.dc.html on the built dialog (checklist AddJob.md),
// at 390 and 1440 (the two projects). The four states the render does not draw are the maintainer-approved ones.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.beforeEach(async ({ page }) => {
  await page.goto(ADD_JOB_ROUTE);
});

test("opens with the link focused, six fields and no others, and the page does not scroll sideways", async ({
  page,
}) => {
  const dialog = await dialogOf(page);
  await expect(page.getByLabel("Link to the posting")).toBeFocused();
  await expect(dialog.locator("input, textarea")).toHaveCount(6);
  await expect(page.getByLabel("Link to the posting")).toHaveAttribute("type", "url");
  await expect(page.getByLabel("Notes (optional)")).toHaveAttribute("rows", "3");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await expectNoAccessibilityViolations(page);
});

test("matches the design's box: 520 wide, padding 28, radius 18, 18 px rhythm, title 24 px; full screen on a phone", async ({
  page,
}) => {
  const dialog = await dialogOf(page);
  const box = await dialog.boundingBox();
  const style = await styleOf(dialog, "padding-top", "border-top-left-radius", "row-gap", "background-color");
  expect(style["background-color"]).toBe(await cssColor(page, "--color-surface"));
  if (isPhone(page)) {
    expect(box).toMatchObject({ x: 0, y: 0, width: 390 });
    expect(style).toMatchObject({ "padding-top": "16px", "border-top-left-radius": "0px", "row-gap": "18px" });
    expect(await dialog.evaluate((node) => getComputedStyle(node).boxShadow)).toBe("none");
  } else {
    expect(box).toMatchObject({ x: 460, y: 72, width: 520 });
    expect(style).toMatchObject({ "padding-top": "28px", "border-top-left-radius": "18px", "row-gap": "18px" });
  }
  const title = await styleOf(dialog.getByRole("heading", { level: 2 }), "font-size", "letter-spacing");
  expect(title["font-size"]).toBe("24px");
  expect(Number.parseFloat(title["letter-spacing"])).toBeCloseTo(-0.24, 1);
  const close = dialog.getByRole("button", { name: "Close" });
  const closeBox = await close.boundingBox();
  expect([closeBox?.width, closeBox?.height]).toEqual([44, 44]);
  expect((await styleOf(close, "border-top-left-radius"))["border-top-left-radius"]).toBe("10px");
  const intro = await styleOf(dialog.getByText(/we never open the link/), "font-size", "line-height", "color");
  expect(intro["font-size"]).toBe("14px");
  expect(intro.color).toBe(await cssColor(page, "--color-muted"));
});

test("the controls: 46 px inputs, 13/600 labels, notes with radius 8 and padding 10, 12 px counter", async ({
  page,
}) => {
  const dialog = await dialogOf(page);
  for (const name of ["Link to the posting", "Company", "Job title", "Location (optional)", "Salary (optional)"]) {
    const input = dialog.getByLabel(name);
    expect(await styleOf(input, "min-height", "border-top-left-radius", "font-size", "padding-left")).toStrictEqual({
      "min-height": "46px",
      "border-top-left-radius": "10px",
      "font-size": "15px",
      "padding-left": "12px",
    });
  }
  expect(await styleOf(dialog.locator("label").first(), "font-size", "font-weight")).toStrictEqual({
    "font-size": "13px",
    "font-weight": "600",
  });
  expect(
    await styleOf(dialog.getByLabel("Notes (optional)"), "border-top-left-radius", "padding-top", "font-size"),
  ).toStrictEqual({
    "border-top-left-radius": "8px",
    "padding-top": "10px",
    "font-size": "14px",
  });
  // 3 rows of 14 px text at the browser's normal line height, plus padding 10 and the 1 px border: the render's 73 px.
  expect(Math.abs(((await dialog.getByLabel("Notes (optional)").boundingBox())?.height ?? 0) - 73)).toBeLessThanOrEqual(
    2,
  );
  expect(await styleOf(page.getByTestId("add-job-counter"), "font-size", "color")).toStrictEqual({
    "font-size": "12px",
    color: await cssColor(page, "--color-muted"),
  });
});

test("Company + Job title and Location + Salary sit side by side on desktop and stack on a phone", async ({ page }) => {
  const dialog = await dialogOf(page);
  for (const [first, second] of [
    ["Company", "Job title"],
    ["Location (optional)", "Salary (optional)"],
  ] as const) {
    const a = await dialog.getByLabel(first).boundingBox();
    const b = await dialog.getByLabel(second).boundingBox();
    if (isPhone(page)) {
      expect(b?.y).toBeGreaterThan((a?.y ?? 0) + (a?.height ?? 0));
      expect(b?.x).toBe(a?.x);
    } else {
      expect(b?.y).toBe(a?.y);
      expect((b?.x ?? 0) - ((a?.x ?? 0) + (a?.width ?? 0))).toBe(12);
    }
  }
});

test("the buttons: Cancel secondary and 'Add to my list' primary, 48 px, radius 12, right-aligned", async ({
  page,
}) => {
  const dialog = await dialogOf(page);
  const cancel = dialog.getByRole("button", { name: "Cancel" });
  const add = dialog.getByRole("button", { name: "Add to my list" });
  for (const button of [cancel, add]) {
    expectDialogButtonHeight((await button.boundingBox())?.height);
    expect(await styleOf(button, "border-top-left-radius", "font-size", "font-weight")).toStrictEqual({
      "border-top-left-radius": "12px",
      "font-size": "15px",
      "font-weight": "600",
    });
  }
  expect((await styleOf(add, "background-color"))["background-color"]).toBe(await cssColor(page, "--color-accent"));
  const [cancelBox, addBox, dialogBox] = [
    await cancel.boundingBox(),
    await add.boundingBox(),
    await dialog.boundingBox(),
  ];
  expect((addBox?.x ?? 0) + (addBox?.width ?? 0)).toBeCloseTo(
    (dialogBox?.x ?? 0) + (dialogBox?.width ?? 0) - (isPhone(page) ? 16 : 29),
    0,
  );
  expect((addBox?.x ?? 0) - ((cancelBox?.x ?? 0) + (cancelBox?.width ?? 0))).toBe(12);
});

test("the scrim is the design's: 45% ink in light, 60% black in dark", async ({ page }) => {
  await dialogOf(page);
  expect(await scrimColor(page)).toBe("rgba(20, 22, 26, 0.45)");
  await page.emulateMedia({ colorScheme: "dark" });
  expect(await scrimColor(page)).toBe("rgba(0, 0, 0, 0.6)");
});

test("the counter reads '0 of 10 added today.' after the permission sentence", async ({ page }) => {
  await dialogOf(page);
  await expect(page.getByTestId("add-job-counter")).toHaveText(
    "Only add jobs you're allowed to use. 0 of 10 added today.",
  );
});

test("keeps the focus inside while open (Tab and Shift+Tab)", async ({ page }) => {
  await dialogOf(page);
  await expectFocusTrapped(page, 14);
});

test("state a) field errors: three required fields marked in danger, announced, the first focused", async ({
  page,
}) => {
  const dialog = await dialogOf(page);
  await dialog.getByRole("button", { name: "Add to my list" }).click();
  const messages = dialog.getByText("This field is required.");
  await expect(messages).toHaveCount(3);
  const danger = await cssColor(page, "--color-danger");
  expect(await styleOf(messages.first(), "font-size", "color")).toStrictEqual({ "font-size": "13px", color: danger });
  for (const name of ["Link to the posting", "Company", "Job title"]) {
    const input = dialog.getByLabel(name);
    await expect(input).toHaveAttribute("aria-invalid", "true");
    expect((await styleOf(input, "border-top-color"))["border-top-color"]).toBe(danger);
    await expect(input).toHaveAccessibleDescription("This field is required.");
  }
  await expect(dialog.getByLabel("Link to the posting")).toBeFocused();
  await expectNoAccessibilityViolations(page);
  // Typing a valid value clears its message.
  await dialog.getByLabel("Company").fill("Acme");
  await expect(messages).toHaveCount(2);
});

test("state a) a link that is not https is refused before anything is sent", async ({ page }) => {
  const requests: string[] = [];
  page.on("request", (request) => requests.push(request.url()));
  await fillRequired(page);
  await page.getByLabel("Link to the posting").fill("http://example.org/jobs/1");
  await page.getByRole("button", { name: "Add to my list" }).click();
  await expect(page.getByText(/Enter a full https link/)).toBeVisible();
  expect(requests.filter((url) => url.includes("example.org"))).toEqual([]);
});

test("state b) limit reached: the counter is the danger sentence and 'Add to my list' is disabled", async ({
  page,
}) => {
  await page.evaluate(() => {
    window.localStorage.setItem("tl.e2eAddedToday", "10");
  });
  await page.reload();
  const counter = page.getByTestId("add-job-counter");
  await expect(counter).toContainText(/^You've added 10 of 10 today\. You can add more after .+\.$/);
  expect((await styleOf(counter, "color")).color).toBe(await cssColor(page, "--color-danger"));
  await expect(page.getByRole("button", { name: "Add to my list" })).toBeDisabled();
});

test("state d) server error: a danger message above the buttons, every input kept, the button back", async ({
  page,
}) => {
  await page.evaluate(() => {
    window.localStorage.setItem("tl.e2eAddJobFail", "1");
  });
  await page.reload();
  const dialog = await dialogOf(page);
  await fillRequired(page);
  await dialog.getByLabel("Notes (optional)").fill("Ana's referral");
  const add = dialog.getByRole("button", { name: "Add to my list" });
  await add.click();
  const alert = dialog.getByRole("alert");
  await expect(alert).toHaveText("We couldn't add this job. Check your connection and try again.");
  expect((await styleOf(alert, "color")).color).toBe(await cssColor(page, "--color-danger"));
  const [alertBox, addBox] = [await alert.boundingBox(), await add.boundingBox()];
  expect((alertBox?.y ?? 0) + (alertBox?.height ?? 0)).toBeLessThanOrEqual(addBox?.y ?? 0);
  await expect(dialog.getByLabel("Notes (optional)")).toHaveValue("Ana's referral");
  await expect(dialog.getByLabel("Company")).toHaveValue("Acme");
  await expect(add).toBeEnabled();
  // The failure was once: sending again works.
  await add.click();
  await expect(page).toHaveURL(/\/en\/today/);
});

for (const [from, path] of [
  ["today", "/en/today"],
  ["applications", "/en/applications"],
] as const) {
  test(`Escape, Close and Cancel return to ${from}`, async ({ page }) => {
    for (const how of ["Escape", "Close", "Cancel"]) {
      await page.goto(`/en/add-job?from=${from}`);
      const dialog = await dialogOf(page);
      if (how === "Escape") await page.keyboard.press("Escape");
      else await dialog.getByRole("button", { name: how }).click();
      await expect(page, how).toHaveURL((url) => url.pathname.replace(/\/$/, "") === path);
    }
  });
}

test("a successful add returns to Today and the job is in New with 'Added by you, from example.org'", async ({
  page,
}) => {
  const requests: string[] = [];
  page.on("request", (request) => requests.push(request.url()));
  const dialog = await dialogOf(page);
  await fillRequired(page);
  await dialog.getByRole("button", { name: "Add to my list" }).click();
  await expect(page).toHaveURL(/\/en\/today/);
  const card = page.getByRole("article").filter({ hasText: "Backend Engineer" }).first();
  await expect(card).toBeVisible();
  await expect(card).toContainText("Added by you, from example.org");
  // Nothing ever asked for the link itself, or for an icon or preview of it.
  expect(requests.filter((url) => url.includes("example.org"))).toEqual([]);
});

test("a successful add from My applications returns there", async ({ page }) => {
  await page.goto("/en/add-job?from=applications");
  const dialog = await dialogOf(page);
  await fillRequired(page);
  await dialog.getByRole("button", { name: "Add to my list" }).click();
  await expect(page).toHaveURL(/\/en\/applications/);
});

test("an unknown ?from= falls back to Today", async ({ page }) => {
  await page.goto("/en/add-job?from=https://evil.example");
  await (await dialogOf(page)).getByRole("button", { name: "Cancel" }).click();
  await expect(page).toHaveURL(/\/en\/today/);
});
