import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/Maintenance.dc.html: the page and its `acctOpen` state (the account menu under the avatar).
const row: ScreenRow = {
  screen: "maintenance",
  design: "Maintenance.dc.html",
  checklist: "Maintenance.md",
  reference: "Maintenance.png",
  route: "/en/maintenance",
  states: [
    { name: "default" },
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        // open: MinimalHeader lands at consolidate (WP02). Until then this page has its interim header with no
        // avatar menu, so the state cannot be reached here; it is skipped, not faked.
        const avatar = page.getByRole("button", { name: "Account menu" });
        skipWhen((await avatar.count()) === 0, "MinimalHeader lands at consolidate (WP02)");
        await avatar.click();
        await expect(page.getByRole("menu", { name: "Account" })).toBeVisible();
      },
    },
  ],
};

export default row;
