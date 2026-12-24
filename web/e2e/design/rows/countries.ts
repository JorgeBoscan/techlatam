import { expect, type Page } from "@playwright/test";

import { COUNTRIES_PATH, newerCountries, noNumbers, reshaped, serve } from "../../helpers/live-answers";
import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Countries.dc.html. The shell states (menuOpen, langOpen) are WP02's: see rows/shell.ts.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
  };

/** The page after a newer live answer (v1-67): `answer` is served, the page reloaded, and `shows` waits for it to draw. */
const live =
  (answer: string, shows: (page: Page) => Promise<void>) =>
  async (page: Page): Promise<void> => {
    await serve(page, COUNTRIES_PATH, answer);
    await page.goto("/en/countries");
    await shows(page);
    await page.evaluate(() => document.fonts.ready);
  };

const row: ScreenRow = {
  screen: "countries",
  design: "Countries.dc.html",
  checklist: "Countries.md",
  reference: "Countries.png",
  route: "/en/countries",
  states: [
    { name: "default" },
    // Spanish and Portuguese names and stats lines are longer: no overflow, no page scroll.
    {
      name: "es",
      prepare: goto("/es/countries"),
    },
    {
      name: "pt",
      prepare: goto("/pt/countries"),
    },
    // A newer answer: Chile qualifies, Brazil is gone, and a country this build has no page for shows as text.
    {
      name: "live",
      prepare: live(newerCountries(reshaped), (page) => expect(page.locator("main")).toContainText("Atlantis")),
    },
    // A newer answer with no numbers: the cards give way to the "No numbers yet" card.
    {
      name: "liveNoNumbers",
      prepare: live(newerCountries(noNumbers), (page) => expect(page.locator("main")).toContainText("No numbers yet")),
    },
  ],
};

export default row;
