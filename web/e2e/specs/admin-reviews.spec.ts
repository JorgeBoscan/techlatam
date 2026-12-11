// The admin Service reviews page (F12, AdminReviews.dc.html): the figures, the distribution and the latest comments for
// an admin, an empty page for no reviews, the not-found page for a user. The measurements and screenshots are in
// web/e2e/design/rows/admin-reviews.ts.
import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll } from "../helpers";

async function open(page: Page, variant?: "empty" | "error"): Promise<void> {
  await page.addInitScript(
    ({ key, name }: { key: string; name: string }) => {
      window.localStorage.setItem("tl.e2eRole", "admin");
      if (name) window.sessionStorage.setItem(key, name);
    },
    { key: "tl.mockAdminReviews", name: variant ?? "" },
  );
  await page.goto("/en/admin/reviews");
}

test("an admin sees the averages, the distribution 5 to 1 and the latest comments, with no author", async ({
  page,
}) => {
  await open(page);
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Service reviews" })).toBeVisible();
  await expect(main.getByText("4.2 / 5")).toBeVisible();
  await expect(main.getByText("118 reviews")).toBeVisible();
  await expect(main.getByText("1 star", { exact: true })).toBeVisible();
  await expect(main.getByText("5 stars · Dec 9, 2026")).toBeVisible();
  await expect(main.getByText("Found three roles I would not have searched for.")).toBeVisible();
  await expect(
    page.getByRole("navigation", { name: "Admin" }).getByRole("link", { name: "Service reviews" }),
  ).toHaveAttribute("aria-current", "page");
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
});

test("with no reviews every figure is zero and the list says so", async ({ page }) => {
  await open(page, "empty");
  const main = page.getByRole("main");
  await expect(main.getByText("No reviews yet.")).toBeVisible();
  await expect(main.getByText("0.0 / 5").first()).toBeVisible();
  await expect(main.getByText("0 reviews").first()).toBeVisible();
  await expectNoHorizontalPageScroll(page);
});

test("a user gets the not-found page, never the reviews", async ({ page }) => {
  await page.goto("/en/admin/reviews");
  await expect(page.getByRole("heading", { name: "This page does not exist" })).toBeVisible();
  await expect(page.getByText("Latest comments")).toHaveCount(0);
});
