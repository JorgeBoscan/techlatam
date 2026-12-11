// The Admin overview (FR-011): an admin sees it; a user gets the not-found page; neither scrolls sideways. The admin
// session is the mock's "admin" seed, picked before the first load the way onboarding.spec.ts does it. The page's
// measurements, states and keyboard order are in web/e2e/design/interactions/admin.spec.ts.
import { expect, type Page, test } from "@playwright/test";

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

test("the overview shows no warning below the threshold", async ({ page }) => {
  await openOverview(page);
  await expect(page.getByTestId("signup-burst")).toHaveCount(0);
});
