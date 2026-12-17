// v1-28 FR-008: with JavaScript off, a control that needs scripts (the theme toggle, the phone menu button, the language
// button) is not shown, so nobody taps a button that does nothing. Public pages, at phone and desktop.
import { expect, test } from "@playwright/test";

const PAGES = ["/en", "/en/sources", "/en/sign-in", "/en/privacy", "/en/this-page-does-not-exist"];
const CONTROLS = ["Switch light or dark theme", "Open menu", "Language", "Pause demo", "Scene "];

test.describe("scripts off", () => {
  test.use({ javaScriptEnabled: false });
  for (const path of PAGES) {
    test(`${path}: no visible control that needs scripts`, async ({ page }) => {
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
});
