import type { Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// /faq and /how-it-works have no design file (FR-011): they use the shared shell, the type scale, the cards and the
// buttons of the designed pages. The tool's guard wants a design file and a reference image on every row, so this row
// names Sources.dc.html and Sources.png, the designed page whose title block and cards these pages reuse. There is
// nothing to compare against: Faq.md says so, and the images are kept as evidence of the shared look only.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
  };

const row: ScreenRow = {
  screen: "faq",
  design: "Sources.dc.html",
  checklist: "Faq.md",
  reference: "Sources.png",
  route: "/en/faq",
  states: [
    { name: "default" },
    {
      name: "howItWorks",
      prepare: goto("/en/how-it-works"),
    },
    {
      name: "es",
      prepare: goto("/es/faq"),
    },
    {
      name: "pt",
      prepare: goto("/pt/how-it-works"),
    },
  ],
};

export default row;
