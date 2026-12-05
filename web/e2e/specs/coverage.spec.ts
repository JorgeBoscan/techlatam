// The Coverage page (PRD F9) in a real browser, against the built static export: the data state at 390x844 and
// 1440x900 with no horizontal page scroll, the companies list as a scroll box (desktop) or behind "Show all"
// (phone), and the page in all three languages. The empty state is built from `COVERAGE_FIXTURE=empty`; its
// content is covered by src/app/[locale]/(public)/coverage/page.test.tsx and its screenshots.
import { expect, test } from "@playwright/test";

import { expectNoHorizontalPageScroll } from "../helpers";

// Mirrors web/fixtures/coverage.json (a literal, so the page is compared with the fixture, not with itself).
const COMPANIES = 30;
const FIRST_COMPANY = "Alderwood Labs";
const LAST_COMPANY = "Dunmore Cloud";
const TOTAL = "569";
const SCROLL_BOX = "Companies with open jobs, scrollable list";

// The two Playwright projects are the two viewports under test: phone is 390x844, desktop 1440x900.
test("desktop: the companies list is a focusable scroll box of its own, with no horizontal page scroll", async ({
  page,
}, testInfo) => {
  // Skipped on the other project: that project's viewport is the one this test needs.
  test.skip(testInfo.project.name !== "desktop", "needs the desktop viewport");
  await page.goto("/en/coverage");
  await expect(page.getByRole("heading", { level: 1, name: "What we cover" })).toBeVisible();
  await expectNoHorizontalPageScroll(page);

  const box = page.getByRole("region", { name: SCROLL_BOX });
  await expect(box).toBeVisible();
  await expect(box.getByRole("listitem")).toHaveCount(COMPANIES);
  expect(await box.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
  await box.focus();
  await expect(box).toBeFocused();
  await expect(page.getByText("Show all", { exact: false })).toBeHidden();
});

test("phone: ten companies, then Show all opens a native details with the rest", async ({ page }, testInfo) => {
  // Skipped on the other project: that project's viewport is the one this test needs.
  test.skip(testInfo.project.name !== "phone", "needs the phone viewport");
  await page.goto("/en/coverage");
  await expectNoHorizontalPageScroll(page);

  await expect(page.getByRole("region", { name: SCROLL_BOX })).toBeHidden();
  const summary = page.getByText(`Show all (${String(COMPANIES)})`);
  await expect(summary).toBeVisible();
  await expect(page.getByText(FIRST_COMPANY).locator("visible=true")).toHaveCount(1);
  await expect(page.getByText(LAST_COMPANY).locator("visible=true")).toHaveCount(0);

  await summary.click();
  await expect(page.getByText(LAST_COMPANY).locator("visible=true")).toHaveCount(1);
  await expect(page.getByText("Show fewer")).toBeVisible();
  await expectNoHorizontalPageScroll(page);
});

for (const locale of ["en", "es", "pt"] as const) {
  test(`${locale}: loads with the fixture's total and no horizontal scroll`, async ({ page }) => {
    await page.goto(`/${locale}/coverage`);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByText(TOTAL, { exact: true })).toBeVisible();
    await expectNoHorizontalPageScroll(page);
  });
}
