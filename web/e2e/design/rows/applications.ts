import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Applications.dc.html: vBoard (default, Show closed ticked as the source draws it), vList, and the
// checkbox unticked, which hides the Closed column.
// statusMenu and noMatches are product states no render shows (the move control and the no-hits message).
const row: ScreenRow = {
  screen: "applications",
  design: "Applications.dc.html",
  checklist: "Applications.md",
  reference: "Applications.png",
  route: "/en/applications",
  states: [
    { name: "default" },
    {
      name: "vList",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("tab", { name: "List" }).click();
        await expect(page.getByRole("tab", { name: "List" })).toHaveAttribute("aria-selected", "true");
      },
    },
    {
      name: "closedHidden",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("checkbox", { name: "Show closed" }).uncheck();
        await expect(page.getByRole("article")).toHaveCount(4);
      },
    },
    {
      name: "statusMenu",
      prepare: async (page: Page): Promise<void> => {
        await page
          .getByRole("button", { name: /^Saved\./ })
          .first()
          .click();
        await expect(page.getByRole("menuitem").first()).toBeVisible();
      },
    },
    {
      name: "noMatches",
      prepare: async (page: Page): Promise<void> => {
        await page.getByLabel("Search by company or title").fill("zzzz-no-such-job");
        await expect(page.getByRole("heading", { name: "No applications match your search" })).toBeVisible();
      },
    },
  ],
};

export default row;
