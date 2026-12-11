import { expect, type Page } from "@playwright/test";

import type { ScreenRow, ScreenState } from "../lib/rows";

// docs/design/pages/AdminReviews.dc.html: the page with figures, and (built from the same tiles and text styles, no
// render draws it) with no reviews at all. The stand-in API picks the variant (`sessionStorage.tl.mockAdminReviews`).
const variant = (name: string, which: string): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    await page.goto("/en/admin/reviews");
    await page.evaluate(
      ([roleKey, variantKey, value]) => {
        window.localStorage.setItem(roleKey ?? "", "admin");
        if (value) window.sessionStorage.setItem(variantKey ?? "", value);
        else window.sessionStorage.removeItem(variantKey ?? "");
      },
      ["tl.e2eRole", "tl.mockAdminReviews", which],
    );
    await page.reload();
    await expect(page.getByRole("heading", { level: 1, name: "Service reviews" })).toBeVisible();
    await expect(page.getByText("Latest comments")).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
  },
});

const row: ScreenRow = {
  screen: "admin-reviews",
  design: "AdminReviews.dc.html",
  checklist: "AdminReviews.md",
  reference: "AdminReviews.png",
  route: "/en/admin/reviews",
  states: [variant("default", ""), variant("empty", "empty")],
};

export default row;
