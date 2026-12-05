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
  ],
};

export default row;
