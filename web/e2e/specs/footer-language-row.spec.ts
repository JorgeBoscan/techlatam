// v1-40 FR-013: with JavaScript off the footer carries a language row under its links. The render's footer
// (NotFound.dc.html, `.tl-foot-links`: `display: flex; flex-wrap: wrap; gap: 16px 20px`) puts rows of links 16 px apart,
// so on a phone the language row sits 16 px under the last row of links (a row pitch of about 33 px, against 45 before).
// At 1440 px the render has one row and draws no language row: the 28 px (the footer's bottom padding) stays as it was.
import { join } from "node:path";

import { expect, test } from "@playwright/test";

import { OUT_DIR } from "../design/lib/rows";

test.use({ javaScriptEnabled: false });

const PHONE_GAP = 16;
const DESKTOP_GAP = 28;

// Each viewport is its own test, tagged for the project that has it (playwright.config.ts), so it runs once.
for (const viewport of ["phone", "desktop"] as const) {
  for (const scheme of ["light", "dark"] as const) {
    for (const path of ["/en/sources", "/en"]) {
      test(
        `JavaScript off, ${viewport}, ${scheme}, ${path}: the language row's gap under the footer links`,
        { tag: `@js-off-${viewport}` },
        async ({ page }) => {
          await page.emulateMedia({ colorScheme: scheme });
          await page.goto(path);
          const gap = await page.evaluate(() => {
            const links = document.querySelector('footer nav:not([aria-label="Language"])')?.getBoundingClientRect();
            const language = document.querySelector('footer nav[aria-label="Language"]')?.getBoundingClientRect();
            return links && language ? language.top - links.bottom : Number.NaN;
          });
          const phone = (page.viewportSize()?.width ?? 0) <= 640;
          // The evidence image (git-ignored out/shell): the footer as a visitor with JavaScript off sees it.
          if (path === "/en/sources") {
            const name = `footer-nojs-${String(page.viewportSize()?.width ?? 0)}${scheme === "dark" ? "-dark" : ""}.png`;
            await page.locator("footer").screenshot({ path: join(OUT_DIR, "shell", name) });
          }
          expect(Math.abs(gap - (phone ? PHONE_GAP : DESKTOP_GAP)), `gap ${String(gap)} px`).toBeLessThanOrEqual(
            phone ? 2 : 0.5,
          );
        },
      );
    }
  }
}
