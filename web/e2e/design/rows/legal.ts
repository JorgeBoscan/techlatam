import type { Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Legal.dc.html: the Privacy policy tab (the design's own state) and the Terms of use tab.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
  };

const row: ScreenRow = {
  screen: "legal",
  design: "Legal.dc.html",
  checklist: "Legal.md",
  reference: "Legal.png",
  route: "/en/privacy",
  states: [
    { name: "default" },
    {
      name: "terms",
      prepare: goto("/en/terms"),
    },
    {
      name: "es",
      prepare: goto("/es/privacy"),
    },
    // v1-73: the privacy page's two tables are phone cards at 390 (full page, so both are in every capture).
    {
      name: "pt",
      prepare: goto("/pt/privacy"),
    },
  ],
};

export default row;
