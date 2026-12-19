// The Admin overview (FR-011): an admin sees it; a user gets the not-found page; neither scrolls sideways. The admin
// session is the mock's "admin" seed, picked before the first load the way onboarding.spec.ts does it. The page's
// measurements, states and keyboard order are in web/e2e/design/interactions/admin.spec.ts.
import { expect, type Locator, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll } from "../helpers";

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

test("an admin sees the overview with its tiles, charts and ingestion table", async ({ page }) => {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, E2E_ROLE_STORAGE_KEY);
  await page.goto("/en/admin");

  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
  await expect(main.getByText("Service status: running · kill switch at US$10")).toBeVisible();
  await expect(main.getByText("AWS spend this month")).toBeVisible();
  await expect(main.getByText(/jobs open · .* closed today/)).toBeVisible();
  await expect(main.getByRole("heading", { level: 2, name: "Cost by day" })).toBeVisible();
  await expect(main.getByRole("heading", { level: 2, name: "Usage" })).toBeVisible();
  await expect(main.getByRole("table")).toBeVisible();
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
});

test("a user gets the not-found page, never the figures", async ({ page }) => {
  await page.goto("/en/admin");
  await expect(page.getByRole("heading", { name: "This page does not exist" })).toBeVisible();
  await expect(page.getByText(/jobs open/)).toHaveCount(0);
  await expectNoHorizontalPageScroll(page);
});

// F12 follow-up (v1-01): the overview warns when today's sign-ups pass the burst threshold, and says nothing otherwise.
async function openOverview(page: Page, variant?: string): Promise<void> {
  await page.addInitScript(
    ({ roleKey, variantKey, name }: { roleKey: string; variantKey: string; name: string }) => {
      window.localStorage.setItem(roleKey, "admin");
      if (name) window.sessionStorage.setItem(variantKey, name);
    },
    { roleKey: E2E_ROLE_STORAGE_KEY, variantKey: "tl.mockAdminMetrics", name: variant ?? "" },
  );
  await page.goto("/en/admin");
  await expect(page.getByText(/jobs open/)).toBeVisible();
}

test("the overview warns of a sign-up burst, with a link to today's new accounts", async ({ page }) => {
  await openOverview(page, "burst");
  const notice = page.getByTestId("signup-burst");
  await expect(notice).toContainText("31 accounts were created today");
  await expect(notice.getByRole("link", { name: "See today's new accounts" })).toHaveAttribute(
    "href",
    "/en/admin/users?created=today",
  );
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
});

test("the overview's Disabled note keeps a readable width at 390 px, never a word per line", async ({ page }) => {
  await openOverview(page, "disabled");
  const note = page.getByText("Paused while the tenants' terms are reviewed.");
  await expect(note).toBeVisible();
  const box = await note.boundingBox();
  if (!box) throw new Error("the note is not on the page");
  // 10rem (160 px): at 390 the table scrolls inside its card instead of squeezing the note.
  expect(box.width).toBeGreaterThanOrEqual(159);
  expect(box.height).toBeLessThan(60);
  await expectNoHorizontalPageScroll(page);
});

test("the overview shows no warning below the threshold", async ({ page }) => {
  await openOverview(page);
  await expect(page.getByTestId("signup-burst")).toHaveCount(0);
});

// v1-25 / v1-41: the Job boards card (the Sources tab's list) shows a re-run through, a dropped one, a disabled source, and the failures behind a chip. The
// mock's clock moves a re-run Starting (2.5 s), Running (3.5 s), then finished, as the server's list does.
const SCENARIO_KEY = "tl.mockAdminSources";

async function openSources(page: Page, scenario?: string): Promise<void> {
  await page.addInitScript(
    ({ role, key, name }) => {
      window.localStorage.setItem(role, "admin");
      if (name) window.sessionStorage.setItem(key, name);
    },
    { role: E2E_ROLE_STORAGE_KEY, key: SCENARIO_KEY, name: scenario ?? "" },
  );
  await page.goto("/en/admin/sources");
  await expect(page.getByRole("table", { name: "Job boards" })).toBeVisible();
}

function rowOf(page: Page, name: string): Locator {
  return page
    .getByRole("table", { name: "Job boards" })
    .getByRole("row")
    .filter({ has: page.getByRole("cell", { name, exact: true }) });
}

test("a re-run reads Starting, then Running, then the new last run; polling stops", async ({ page }) => {
  test.setTimeout(45_000);
  await openSources(page);
  const getonbrd = rowOf(page, "Get on Board");
  await expect(getonbrd.getByText("Failed")).toBeVisible();
  await page.getByRole("button", { name: "Re-run Get on Board" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
  await expect(getonbrd.getByText("Starting")).toBeVisible();
  await expect(getonbrd.locator("span", { hasText: /^Running$/ })).toBeVisible({ timeout: 15_000 });
  await expect(getonbrd.getByText("OK")).toBeVisible({ timeout: 20_000 });
  // Nothing is starting or running any more: the page stops asking.
  await expect(page.waitForRequest("**/v1/admin/sources", { timeout: 11_000 })).rejects.toThrow();
  await expectNoHorizontalPageScroll(page);
});

test("a re-run the queue dropped says so, and a disabled source says Disabled with its note and no Re-run", async ({
  page,
}) => {
  await openSources(page, "dropped");
  await expect(rowOf(page, "Ashby").getByText("Dropped")).toBeVisible();
  await expect(rowOf(page, "Ashby").getByText("The queued run was not picked up in time. Try again.")).toBeVisible();
  await expectNoAccessibilityViolations(page);
});

test("a disabled source says Disabled with its note and has no Re-run button", async ({ page }) => {
  await openSources(page, "disabled");
  const lever = rowOf(page, "Lever");
  await expect(lever.getByText("Disabled")).toBeVisible();
  await expect(lever.getByText("Paused while the tenants' terms are reviewed.")).toBeVisible();
  await expect(lever.getByRole("button")).toHaveCount(0);
  await expect(rowOf(page, "Get on Board").getByText("Failed")).toHaveCount(0);
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
});

test("a Partial chip opens its failures by keyboard; Escape closes and gives focus back to the chip", async ({
  page,
}) => {
  await openSources(page, "failures");
  const chip = rowOf(page, "Greenhouse").getByRole("button", { name: /Partial/ });
  await chip.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Failures in the last run — Greenhouse" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText("puzzle-consulting-services")).toBeVisible();
  await expect(dialog.getByText("404 not found")).toBeVisible();
  await expectNoAccessibilityViolations(page);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(chip).toBeFocused();
});
