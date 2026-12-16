import { expect, type Page } from "@playwright/test";

import { revealAll } from "../lib/reveal";
import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Main.dc.html below the hero: the sources strip, How it works, Connect your AI, Why
// techlatam, countries, FAQ and the final CTA. The hero is checked by the landing-hero row. Full-page
// captures, so every section is in every image. The only state below the hero is an open FAQ item (the
// source's <details>).
const row: ScreenRow = {
  screen: "landing",
  design: "MainBg.dc.html",
  checklist: "Landing.md",
  reference: "Main.png",
  route: "/en",
  states: [
    { name: "default", prepare: revealAll },
    {
      name: "faqOpen",
      prepare: async (page: Page): Promise<void> => {
        await revealAll(page);
        const first = page.locator("#faq details").first();
        await first.locator("summary").click();
        await expect(first).toHaveAttribute("open", "");
        await expect(first.locator("p")).toBeVisible();
        // The click scrolls the summary into view; the full-page capture would then paint the sticky header
        // mid-page. Back to the top, so the image differs from default only by the open answer.
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
        await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0);
      },
    },
  ],
};

export default row;
