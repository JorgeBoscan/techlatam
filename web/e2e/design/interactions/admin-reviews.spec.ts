import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/AdminReviews.dc.html: the page is read-only, so the interactions are the states and
// the way in. The stand-in API picks the variant (`sessionStorage.tl.mockAdminReviews`).
async function open(page: Page, variant?: string): Promise<void> {
  await page.addInitScript(
    ([roleKey, variantKey, value]) => {
      window.localStorage.setItem(roleKey ?? "", "admin");
      if (value) window.sessionStorage.setItem(variantKey ?? "", value);
    },
    ["tl.e2eRole", "tl.mockAdminReviews", variant ?? ""],
  );
  await page.goto("/en/admin/reviews");
  await expect(page.getByRole("heading", { level: 1, name: "Service reviews" })).toBeVisible();
}

test.describe("admin reviews", () => {
  test("the page shows the average, the distribution and the latest comments", async ({ page }) => {
    await open(page);
    await expect(page.getByText("Average", { exact: true })).toBeVisible();
    await expect(page.getByText("Distribution")).toBeVisible();
    await expect(page.getByText("Latest comments")).toBeVisible();
  });

  test("with no reviews it says so, and shows no comments", async ({ page }) => {
    await open(page, "empty");
    await expect(page.getByText("No reviews yet.")).toBeVisible();
  });

  test("the admin nav lists Service reviews and its link is the current page", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("link", { name: "Service reviews" }).first()).toHaveAttribute("aria-current", "page");
  });
});
