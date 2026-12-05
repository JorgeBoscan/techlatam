import type { Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Countries.dc.html. The shell states (menuOpen, langOpen) are WP02's: see rows/shell.ts.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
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
  ],
};

export default row;
