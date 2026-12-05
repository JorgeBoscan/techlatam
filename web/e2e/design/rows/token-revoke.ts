import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { CONNECT_ROUTE, fitDialog } from "./connect";

// docs/design/pages/TokenRevoke.dc.html: the dialog for the second seeded token (it has a last-use date).
const row: ScreenRow = {
  screen: "token-revoke",
  design: "TokenRevoke.dc.html",
  checklist: "TokenRevoke.md",
  reference: "TokenRevoke.png",
  route: CONNECT_ROUTE,
  states: [
    {
      name: "open",
      prepare: async (page: Page): Promise<void> => {
        await page.locator('[data-testid^="token-revoke-"]').last().click();
        await expect(page.getByRole("dialog", { name: "Revoke this token?" })).toBeVisible();
        await fitDialog(page);
      },
    },
  ],
};

export default row;
