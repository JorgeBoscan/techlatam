// v1-28 FR-008: with JavaScript off, a control that needs scripts (the theme toggle, the phone menu button, the language
// button) is not shown, so nobody taps a button that does nothing. Public pages. v1-29 FR-002, FR-003: and it takes no
// space either: the hero's control strip is not drawn and Sign in sits flush at the bar's end. These run once, on the
// phone project (the `@js-off-phone` tag, see playwright.config.ts): a test with scripts off builds its own context.
import { expect, test } from "@playwright/test";

const PAGES = ["/en", "/en/sources", "/en/sign-in", "/en/privacy", "/en/this-page-does-not-exist"];
const CONTROLS = ["Switch light or dark theme", "Open menu", "Language", "Pause demo", "Scene "];

test.describe("scripts off", () => {
  test.use({ javaScriptEnabled: false });
  for (const path of PAGES) {
    test(`${path}: no visible control that needs scripts @js-off-phone`, async ({ page }) => {
      await page.goto(path);
      const seen = await page.evaluate((names) => {
        const found: string[] = [];
        for (const el of document.querySelectorAll("button")) {
          const label = el.getAttribute("aria-label") ?? el.textContent.trim();
          const visible = el.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 0;
          if (visible && names.some((name) => label.includes(name))) found.push(label);
        }
        return found;
      }, CONTROLS);
      expect(seen, "buttons that are visible without scripts").toEqual([]);
    });
  }

  test("the hero's control strip takes no space @js-off-phone", async ({ page }) => {
    await page.goto("/en");
    const strip = await page.evaluate(() => {
      const el = document.querySelector("main button[aria-pressed]")?.parentElement;
      if (!el) throw new Error("the hero's play button is not in the page");
      return { display: getComputedStyle(el).display, height: el.getBoundingClientRect().height };
    });
    expect(strip.display === "none" || strip.height === 0, `the strip is ${JSON.stringify(strip)}`).toBe(true);
  });

  test("Sign in sits at the bar's content edge @js-off-phone", async ({ page }) => {
    await page.goto("/en");
    const link = page.getByRole("banner").getByRole("link", { name: "Sign in", exact: true });
    await expect(link).toBeVisible();
    const gap = await link.evaluate((el) => {
      const bar = el.closest("header > div");
      if (!bar) throw new Error("the bar is not in the page");
      const box = bar.getBoundingClientRect();
      const edge = box.right - Number.parseFloat(getComputedStyle(bar).paddingRight);
      return edge - el.getBoundingClientRect().right;
    });
    expect(Math.abs(gap), "px between Sign in and the bar's content edge").toBeLessThanOrEqual(2);
  });
});
