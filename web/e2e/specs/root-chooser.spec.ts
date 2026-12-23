// "/" shows the language chooser only without JavaScript (maintainer, 2026-12-05; NFR-010). With JavaScript a visitor
// sees the page background until the redirect, never a flash of the chooser; without it the three links work.
import { expect, test } from "@playwright/test";

const CHOOSER_TEXT = "Choose a language to continue.";

test.describe("with JavaScript", () => {
  test.use({ locale: "es-MX" });

  test("no chooser text shows before the redirect resolves, and the redirect still goes to the negotiated locale", async ({
    page,
  }) => {
    // The country lookup is held, so the redirect cannot happen until the test lets it: the chooser would be on screen.
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route("**/geo.json", async (route) => {
      await held;
      await route.fulfill({ status: 404, body: "" });
    });
    await page.goto("/", { waitUntil: "load" });
    expect(new URL(page.url()).pathname).toBe("/");
    await expect(page.getByText(CHOOSER_TEXT)).toHaveCount(0);
    await expect(page.getByRole("link", { name: /^Continue in / })).toHaveCount(0);
    expect(await page.locator("body").innerText()).not.toContain("techlatam");
    release();
    await expect(page).toHaveURL(/\/es$/);
  });
});

// The chooser's links are checked at each width: a test with scripts off builds its own context and runs once, on the
// project of its width (v1-26 FR-015).
for (const { name, viewport, tag } of [
  { name: "desktop", viewport: { width: 1440, height: 900 }, tag: "@js-off-desktop" },
  { name: "phone", viewport: { width: 390, height: 844 }, tag: "@js-off-phone" },
]) {
  test.describe(`without JavaScript, ${name}`, () => {
    test.use({ javaScriptEnabled: false, viewport });

    test(`the three language links are visible and work (${name})`, { tag }, async ({ page }) => {
      await page.goto("/");
      // Playwright's text and role engines skip everything under <noscript>, so these are CSS locators.
      await expect(page.locator("noscript p", { hasText: CHOOSER_TEXT })).toBeVisible();
      const links = page.locator('nav[aria-label="Languages"] a');
      await expect(links).toHaveCount(3);
      await expect(links).toHaveText(["Continue in English", "Continue in Español", "Continue in Português"]);
      for (const link of await links.all()) await expect(link).toBeVisible();
      await links.filter({ hasText: "Português" }).click();
      await expect(page).toHaveURL(/\/pt$/);
    });
  });
}

test("the root page names every language in a link rel=alternate hreflang, plus x-default", async ({ request }) => {
  const html = await (await request.get("/")).text();
  const alternates = [...html.matchAll(/<link[^>]*rel="alternate"[^>]*>/g)].map((m) => m[0].toLowerCase()); // React writes hrefLang; HTML attribute names are not case-sensitive
  for (const hreflang of ["en", "es", "pt-br", "x-default"]) {
    expect(
      alternates.some((tag) => tag.includes(`hreflang="${hreflang}"`)),
      hreflang,
    ).toBe(true);
  }
});
