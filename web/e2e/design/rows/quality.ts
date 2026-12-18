import type { Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// `/en/quality` (v1-35). No render draws this page (spec C-005), so, like rows/root.ts, it is built from the design
// system and from the pieces of the pages it borrows from (the card and row shape of the Coverage page, the title block
// of Sources). `design` and `reference` name the closest render, Sources, only because the tool needs a file to hold
// the row to: Sources is the nearest public aggregate page with a title block and `surface` cards. Coverage has no
// `.dc.html` of its own. The checklist (Quality.md) is written from the design system, not from that file.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
  };

const row: ScreenRow = {
  screen: "quality",
  design: "Sources.dc.html",
  checklist: "Quality.md",
  reference: "Sources.png",
  route: "/en/quality",
  states: [
    { name: "default" },
    { name: "es", prepare: goto("/es/quality") },
    { name: "pt", prepare: goto("/pt/quality") },
  ],
};

export default row;
