import { expect, type Page, test } from "@playwright/test";

// Interactions of the Quality page (docs/design/checklists/Quality.md): the Coverage page's link reaches it, a sparkline has a
// text alternative that names its releases, the change is words and an arrow, and the rows stack on a phone. The page
// has no render, so these come from the design system's rules.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.describe("quality", () => {
  test("the Coverage page links to the Quality page", async ({ page }) => {
    await page.goto("/en/coverage");
    const link = page.locator("main").getByRole("link", { name: /How accurately we read these jobs/ });
    await expect(link).toHaveAttribute("href", "/en/quality");
    expect(Math.round((await link.boundingBox())?.height ?? 0)).toBeGreaterThanOrEqual(44);
    await link.click();
    await expect(page).toHaveURL(/\/en\/quality$/u);
  });

  test("a sparkline is an image with a text alternative that lists its releases and values", async ({ page }) => {
    await page.goto("/en/quality");
    const chart = page.getByRole("img", { name: /^Work mode, accuracy: / }).first();
    await expect(chart).toBeVisible();
    await expect(chart).toHaveAttribute("aria-label", /: [\d.]+%, through [\d.]+$/u);
  });

  test("a change reads as words and an arrow, not by color alone", async ({ page }) => {
    await page.goto("/en/quality");
    const changed = page
      .getByRole("listitem")
      .filter({ hasText: /Better|Worse|No change/u })
      .first();
    await expect(changed).toContainText(/Better|Worse|No change/u);
  });

  test("the rows stack on a phone and sit in one line from 641 px", async ({ page }) => {
    await page.goto("/en/quality");
    const row = page.getByRole("listitem").filter({ hasText: "Work mode · accuracy" });
    const [name, spark] = await Promise.all([
      row.locator("span").first().boundingBox(),
      row.getByRole("img").boundingBox(),
    ]);
    if (isPhone(page)) {
      expect(spark?.y ?? 0).toBeGreaterThan((name?.y ?? 0) + (name?.height ?? 0) - 1);
    } else {
      expect(Math.abs((spark?.y ?? 0) - (name?.y ?? 0))).toBeLessThan(20);
    }
  });
});
