import { expect, type Page } from "@playwright/test";

import { COUNTRIES_PATH, newerCountries, noNumbers, reshaped, serve } from "../../helpers/live-answers";
import { revealAll } from "../lib/reveal";
import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Main.dc.html below the hero: the sources strip, How it works, Connect your AI, Why
// techlatam, countries, FAQ and the final CTA. The hero is checked by the landing-hero row. Full-page
// captures, so every section is in every image. The only state below the hero is an open FAQ item (the
// source's <details>).
/** The page after a newer live answer (v1-67): `answer` is served, the page reloaded and brought to its end state. */
const live =
  (answer: string) =>
  async (page: Page): Promise<void> => {
    await serve(page, COUNTRIES_PATH, answer);
    await page.goto("/en");
    await revealAll(page);
  };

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
    // A newer answer: Chile qualifies, Brazil is gone, and a country this build has no page for shows as text.
    {
      name: "live",
      prepare: async (page: Page): Promise<void> => {
        await live(newerCountries(reshaped))(page);
        await expect(page.locator("#countries")).toContainText("Atlantis");
      },
    },
    // A newer answer with no numbers: the whole countries band is gone.
    {
      name: "liveNoNumbers",
      prepare: async (page: Page): Promise<void> => {
        await live(newerCountries(noNumbers))(page);
        await expect(page.locator("#countries")).toHaveCount(0);
      },
    },
  ],
};

export default row;
