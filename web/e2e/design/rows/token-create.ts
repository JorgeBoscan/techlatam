import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { CONNECT_ROUTE, fitDialog, openCreate } from "./connect";

// docs/design/pages/TokenCreate.dc.html: the dialog with the name typed in.
const row: ScreenRow = {
  screen: "token-create",
  design: "TokenCreate.dc.html",
  checklist: "TokenCreate.md",
  reference: "TokenCreate.png",
  route: CONNECT_ROUTE,
  states: [
    {
      name: "open",
      prepare: async (page: Page): Promise<void> => {
        await openCreate(page);
        await expect(page.getByRole("dialog", { name: "Create a token" })).toBeVisible();
        await fitDialog(page);
      },
    },
  ],
};

export default row;
