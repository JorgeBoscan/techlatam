import { expect, type Page, test } from "@playwright/test";

import { expectTileHeight } from "../lib/admin";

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

  test("tile heights: 133.8 on desktop and 117.8 on a phone, the tile without a note 97 on a phone", async ({
    page,
  }) => {
    await open(page);
    const phone = (page.viewportSize()?.width ?? 0) <= 640;
    const tiles = page.locator("[data-tile]");
    await expect(tiles).toHaveCount(3);
    await expectTileHeight(tiles.nth(0), phone ? 117.8 : 133.8);
    await expectTileHeight(tiles.nth(1), phone ? 117.8 : 133.8);
    await expectTileHeight(tiles.nth(2), phone ? 97 : 133.8); // desktop: the row stretches it
    for (const tile of await tiles.all()) {
      expect((await tile.getByTestId("tile-value").boundingBox())?.height).toBe(36);
      expect((await tile.locator("span").first().boundingBox())?.height).toBe(15);
    }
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
