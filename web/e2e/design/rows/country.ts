import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Country.dc.html. Mexico has every figure and five companies; Chile (no company list, no
// employment data) is the sparse state; Brasil in es and pt checks the longer text of the other two slugs.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
  };

const row: ScreenRow = {
  screen: "country",
  design: "Country.dc.html",
  checklist: "Country.md",
  reference: "Country.png",
  route: "/en/tech-jobs/mexico",
  states: [
    { name: "default" },
    {
      // The "N more job types" disclosure open, so its chips have a screenshot.
      name: "rolesOpen",
      prepare: async (page: Page): Promise<void> => {
        await page.goto("/en/tech-jobs/mexico");
        await page.locator("details > summary").first().click();
        await expect(page.locator("details[open]")).toHaveCount(1);
      },
    },
    {
      name: "sparse",
      prepare: goto("/en/tech-jobs/chile"),
    },
    {
      name: "es",
      prepare: goto("/es/empleos-tecnologia/brasil"),
    },
    {
      name: "pt",
      prepare: goto("/pt/vagas-tecnologia/brasil"),
    },
  ],
};

export default row;
