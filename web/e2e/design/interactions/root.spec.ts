import { expect, test } from "@playwright/test";

// Interactions of `/` (docs/design/checklists/Root.md): the language links work without JavaScript.
test.describe("root", () => {
  test.use({ javaScriptEnabled: false });

  test(
    "has the three language links without JavaScript, and a click goes there",
    { tag: "@js-off-desktop" },
    async ({ page }) => {
      await page.goto("/");
      // Playwright's role engine skips everything under <noscript>, so these are CSS locators (as root-chooser.spec.ts).
      const links = page.locator('nav[aria-label="Languages"] a');
      await expect(links).toHaveCount(3);
      for (const [index, path] of ["/en", "/es", "/pt"].entries()) {
        await expect(links.nth(index)).toHaveAttribute("href", path);
      }
      await links.nth(1).click();
      await expect(page).toHaveURL(/\/es\/?$/);
    },
  );

  test(
    "carries the landing's title, description and Open Graph tags, not the placeholder",
    { tag: "@js-off-desktop" },
    async ({ page }) => {
      await page.goto("/");
      await expect(page).not.toHaveTitle("techlatam");
      const description = await page.locator('meta[name="description"]').getAttribute("content");
      expect(description).not.toContain("skeleton");
      await expect(page.locator('meta[property="og:title"]')).toHaveCount(1);
      await expect(page.locator('meta[property="og:description"]')).toHaveCount(1);
      // The same sharing image as the landing, as an absolute URL on the site origin (not Next's localhost:3000 default).
      for (const selector of ['meta[property="og:image"]', 'meta[name="twitter:image"]']) {
        await expect(page.locator(selector)).toHaveAttribute("content", /^https:\/\/e2e\.test\//);
      }
    },
  );
});
