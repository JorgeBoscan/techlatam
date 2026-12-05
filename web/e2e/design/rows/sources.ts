import type { Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Sources.dc.html. The phone menu (menuOpen) is the shell's: see rows/shell.ts.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
  };

const row: ScreenRow = {
  screen: "sources",
  design: "Sources.dc.html",
  checklist: "Sources.md",
  reference: "Sources.png",
  route: "/en/sources",
  states: [
    { name: "default" },
    {
      name: "es",
      prepare: goto("/es/sources"),
    },
    {
      name: "pt",
      prepare: goto("/pt/sources"),
    },
  ],
};

export default row;
