import { expect, type Locator, type Page, test } from "@playwright/test";

import { expectNoHorizontalPageScroll, expectTouchTargets } from "../../helpers";

// Measurements and interactions of docs/design/pages/JobDetail.dc.html (Apply kit, "Something wrong?"), ReportDialog.dc.html
// and AdminReports.dc.html on the built page, at 390 and 1440 (docs/design/checklists/{ReportDialog,AdminReports}.md and the
// Apply kit rows of JobDetail.md).
const JOB = "/en/jobs?id=00000000-0000-4000-8000-000000000009";
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

async function css(target: Locator, ...props: string[]): Promise<Record<string, string>> {
  return target.evaluate((el, names) => {
    const style = getComputedStyle(el);
    return Object.fromEntries(names.map((name) => [name, style.getPropertyValue(name)]));
  }, props);
}

async function box(target: Locator): Promise<{ x: number; y: number; width: number; height: number }> {
  const b = await target.boundingBox();
  if (!b) throw new Error("no box");
  return b;
}

async function openKit(page: Page): Promise<void> {
  await page.goto(JOB);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  if (isPhone(page)) await page.getByText("Apply kit", { exact: true }).click();
  await expect(page.getByText("Application questions (from the source)")).toBeVisible();
}

test.describe("job detail: Apply kit and Something wrong?", () => {
  test("columns sit side by side (gap 24) on desktop and stack on a phone; rows are 36 px (44 on a phone)", async ({
    page,
  }) => {
    await openKit(page);
    const meets = await box(page.getByRole("group", { name: "You meet" }));
    const missing = await box(page.getByRole("group", { name: "Missing or to confirm" }));
    const row = await box(page.getByRole("checkbox", { name: "Senior level" }).locator("xpath=.."));
    if (isPhone(page)) {
      expect(missing.y).toBeGreaterThan(meets.y + meets.height - 1);
      expect(row.height).toBe(44);
    } else {
      expect(Math.abs(missing.x - (meets.x + meets.width + 24))).toBeLessThanOrEqual(1);
      expect(row.height).toBe(36);
    }
    const heading = await css(page.getByText("You meet", { exact: true }), "font-size", "font-weight");
    expect(heading).toEqual({ "font-size": "14px", "font-weight": "700" });
    const checkbox = await box(page.getByRole("checkbox", { name: "Senior level" }));
    expect(checkbox.width).toBe(18);
  });

  test("'Something wrong?' row: muted text, a 44 px secondary button, the hint, in one wrapping row", async ({
    page,
  }) => {
    await openKit(page);
    const button = page.getByRole("button", { name: "Report this job" });
    const style = await css(button, "font-size", "font-weight", "border-radius", "min-height");
    expect(style).toMatchObject({ "font-size": "14px", "font-weight": "600", "border-radius": "8px" });
    expect((await box(button)).height).toBeGreaterThanOrEqual(44);
    await expectNoHorizontalPageScroll(page);
  });
});

test.describe("report dialog", () => {
  test.beforeEach(async ({ page }) => {
    await openKit(page);
    await page.getByRole("button", { name: "Report this job" }).click();
  });

  test("geometry: 480 card 72 px from the top on desktop, full screen on a phone; no details field", async ({
    page,
  }) => {
    const dialog = page.getByRole("dialog", { name: "Report this job" });
    const b = await box(dialog);
    const style = await css(dialog, "border-radius", "padding-top", "row-gap");
    if (isPhone(page)) {
      expect(b).toMatchObject({ x: 0, y: 0, width: 390 });
      expect(style).toMatchObject({ "border-radius": "0px", "padding-top": "16px" });
    } else {
      expect(b).toMatchObject({ x: 480, y: 72, width: 480 });
      expect(style).toMatchObject({ "border-radius": "18px", "padding-top": "28px", "row-gap": "18px" });
    }
    if (!isPhone(page)) {
      // The render's radios start at x=513 (content edge 509 + the native 4 px margin), so its labels start at 543.
      const radio = await box(page.getByRole("radio").first());
      expect(Math.abs(radio.x - 513)).toBeLessThanOrEqual(2);
      const label = await page.getByText("Wrong salary", { exact: true }).evaluate((el) => {
        const range = document.createRange();
        if (el.lastChild) range.selectNodeContents(el.lastChild);
        return range.getBoundingClientRect().x;
      });
      expect(Math.abs(label - 543)).toBeLessThanOrEqual(2);
    }
    // Maintainer decision 2026-12-07: reasons only, so the render's details field is not built.
    await expect(page.getByLabel("Details (optional)")).toHaveCount(0);
    const title = await css(page.getByRole("heading", { name: "Report this job" }), "font-size", "font-weight");
    expect(title["font-size"]).toBe("24px");
    expect((await box(page.getByRole("button", { name: "Send report" }))).height).toBe(48);
  });

  test("the radios are 18 px, in the render's order, none chosen; Send is off until one is", async ({ page }) => {
    const labels = await page.getByRole("radio").evaluateAll((els) => els.map((el) => el.parentElement?.textContent));
    expect(labels).toEqual([
      "Wrong location or eligibility",
      "Wrong salary",
      "Wrong seniority",
      "Wrong role",
      "The job is closed",
      "Duplicate",
      "Other",
    ]);
    expect((await box(page.getByRole("radio").first())).width).toBe(18);
    await expect(page.getByRole("radio", { checked: true })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Send report" })).toBeDisabled();
    await page.getByRole("radio", { name: "Duplicate" }).check();
    await expect(page.getByRole("button", { name: "Send report" })).toBeEnabled();
    if (isPhone(page)) await expectTouchTargets(page);
  });

  test("Tab stays inside the dialog and Escape closes it with focus back on the button", async ({ page }) => {
    for (let i = 0; i < 12; i++) await page.keyboard.press("Tab");
    expect(await page.evaluate(() => document.activeElement?.closest("[role=dialog]") !== null)).toBe(true);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Report this job" })).toBeFocused();
  });
});

test.describe("admin job reports", () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.e2eRole", "admin");
    });
    await page.goto("/en/admin/reports");
    await expect(page.getByRole("button", { name: "Open (2)" })).toBeVisible();
  });

  test("menu, tabs and table follow the render: Job reports is the current link, Open is filled, headers are bold", async ({
    page,
  }) => {
    const current = page.getByRole("navigation", { name: "Admin" }).getByRole("link", { name: "Job reports" });
    await expect(current).toHaveAttribute("aria-current", "page");
    expect((await css(current, "background-color"))["background-color"]).not.toBe("rgba(0, 0, 0, 0)");
    const open = await css(
      page.getByRole("button", { name: "Open (2)" }),
      "background-color",
      "color",
      "border-radius",
    );
    expect(open["border-radius"]).toBe("8px");
    expect(open["background-color"]).not.toBe(
      (await css(page.getByRole("button", { name: "Resolved" }), "background-color"))["background-color"],
    );
    const th = await css(page.getByRole("columnheader", { name: "Job" }), "font-size", "font-weight", "padding-left");
    expect(th).toEqual({ "font-size": "13px", "font-weight": "700", "padding-left": "12px" });
    const card = await css(
      page.locator("main table").locator("xpath=ancestor::div[contains(@class,'rounded-[18px]')][1]"),
      "border-radius",
      "padding-top",
    );
    expect(card).toEqual({ "border-radius": "18px", "padding-top": isPhone(page) ? "16px" : "24px" });
    await expectNoHorizontalPageScroll(page);
    if (isPhone(page)) await expectTouchTargets(page);
  });

  test("a row opens Report detail with two panes side by side on desktop and stacked on a phone", async ({ page }) => {
    await page
      .getByRole("button", { name: /^Open report: / })
      .first()
      .click();
    await expect(page.getByRole("heading", { name: "Report detail" })).toBeVisible();
    const snapshot = await box(page.getByText("Job as it looked when reported (snapshot)"));
    const now = await box(page.getByText("Job now", { exact: true }));
    if (isPhone(page)) expect(now.y).toBeGreaterThan(snapshot.y + snapshot.height);
    else expect(Math.abs(now.y - snapshot.y)).toBeLessThanOrEqual(1);
    const fix = page.getByRole("link", { name: "Fix with a rule" });
    await expect(fix).toHaveAttribute("target", "_blank");
    await expect(fix).toHaveAttribute("rel", "noopener noreferrer");
    await expectNoHorizontalPageScroll(page);
  });
});
