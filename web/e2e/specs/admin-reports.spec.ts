// The admin Job reports page (F14): an admin lists the open groups, opens one, resolves it and finds it under Resolved; a
// user gets the not-found page. The admin session is the mock's "admin" seed (see admin.spec.ts). The page's states are
// in web/e2e/design/rows/admin-reports.ts.
import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

test("an admin resolves a report and finds the group under Resolved", async ({ page }) => {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, E2E_ROLE_STORAGE_KEY);
  await page.goto("/en/admin/reports");

  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Job reports" })).toBeVisible();
  await expect(main.getByRole("button", { name: "Open (2)" })).toBeVisible();
  await expect(main.getByRole("table")).toBeVisible();
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);
  if ((page.viewportSize()?.width ?? 0) <= 640) await expectTouchTargets(page);

  await main.getByRole("button", { name: /^Open report: junior data role/ }).click();
  await expect(main.getByRole("heading", { level: 2, name: "Report detail" })).toBeVisible();
  await expect(main.getByText("Job as it looked when reported (snapshot)")).toBeVisible();
  const rule = main.getByRole("link", { name: "Fix with a rule" });
  await expect(rule).toHaveAttribute("target", "_blank");
  await expect(rule).toHaveAttribute("rel", /noopener/);

  await main.getByRole("button", { name: "Mark resolved" }).click();
  await expect(main.getByRole("button", { name: "Open (1)" })).toBeVisible();
  await expect(main.getByRole("heading", { name: "Report detail" })).toHaveCount(0);
  await main.getByRole("button", { name: "Resolved" }).click();
  await expect(main.getByRole("row")).toHaveCount(3); // header + the seeded resolved group + the one just resolved
});

test("a user gets the not-found page, never the reports", async ({ page }) => {
  await page.goto("/en/admin/reports");
  await expect(page.getByRole("heading", { name: "This page does not exist" })).toBeVisible();
  await expect(page.getByRole("table")).toHaveCount(0);
});
