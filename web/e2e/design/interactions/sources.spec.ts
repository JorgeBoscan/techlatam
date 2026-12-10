import { expect, type Page, test } from "@playwright/test";

import { JOB_SOURCES } from "../../../src/app/[locale]/(public)/sources/sources-data";

// Interactions of docs/design/pages/Sources.dc.html on the built page: "Request removal", and the table card that
// scrolls sideways inside itself on a phone.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.describe("sources", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/en/sources");
  });

  test('"Request removal" is the removal contact link, as the current page has it (a mailto)', async ({ page }) => {
    const button = page.getByRole("link", { name: "Request removal" });
    await expect(button).toHaveAttribute("href", "mailto:hola@techlatam.dev");
    expect(Math.round((await button.boundingBox())?.height ?? 0)).toBeGreaterThanOrEqual(44);
  });

  test("the table scrolls inside its card on a phone and never widens the page", async ({ page }) => {
    const scroller = page.locator("table").locator("xpath=..");
    const overflow = await scroller.evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }));
    if (isPhone(page)) {
      expect(overflow.scroll).toBeGreaterThan(overflow.client);
      await scroller.evaluate((el) => {
        el.scrollLeft = el.scrollWidth;
      });
      expect(await scroller.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0);
    } else {
      expect(overflow.scroll).toBeLessThanOrEqual(overflow.client);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });

  test("lists every source with its type pill and credit", async ({ page }) => {
    const rows = page.locator("tbody tr");
    await expect(rows).toHaveCount(JOB_SOURCES.length);
    await expect(rows.filter({ hasText: "Remote OK" })).toContainText("Job board");
    await expect(rows.filter({ hasText: "Greenhouse" })).toContainText("Company job boards");
  });
});
