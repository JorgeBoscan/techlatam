import { expect, test } from "@playwright/test";

// Interactions of docs/design/pages/Countries.dc.html on the built page: each tile is a link to its country page.
test.describe("countries", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/en/countries");
  });

  test("a country tile opens that country's page", async ({ page }) => {
    await page.getByRole("link", { name: /^Mexico/ }).click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/mexico\/?$/);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Remote tech jobs you can take from Mexico");
  });

  test("the tiles are a grid of at least 240 px columns with a 12 px gap, and each shows a name and a stats line", async ({
    page,
  }) => {
    const tiles = page.locator("main a[href*='/tech-jobs/']");
    expect(await tiles.count()).toBeGreaterThan(1);
    const [a, b] = [await tiles.nth(0).boundingBox(), await tiles.nth(1).boundingBox()];
    expect(a?.width ?? 0).toBeGreaterThanOrEqual(240);
    // Tiles in one row are 12 px apart; on a phone the second is in the next row, 12 px below.
    const gap =
      (b?.x ?? 0) > (a?.x ?? 0)
        ? (b?.x ?? 0) - ((a?.x ?? 0) + (a?.width ?? 0))
        : (b?.y ?? 0) - ((a?.y ?? 0) + (a?.height ?? 0));
    expect(Math.round(gap)).toBe(12);
    await expect(tiles.first().locator("strong")).not.toBeEmpty();
    await expect(tiles.first()).toContainText(/eligible jobs · \d+% publish salary/);
  });
});
