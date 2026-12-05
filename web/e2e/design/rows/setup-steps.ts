import { expect, type Page } from "@playwright/test";

import type { ScreenRow, ScreenState } from "../lib/rows";
import { CONNECT_ROUTE, fitDialog } from "./connect";

// docs/design/pages/SetupSteps.dc.html: the placeholder variant, one state per assistant tab.
const TABS = [
  ["cDesktop", "claudeDesktop"],
  ["cCode", "claudeCode"],
  ["cCodex", "codex"],
  ["cCursor", "cursor"],
  ["cOther", "other"],
] as const;

const states: ScreenState[] = TABS.map(([name, tab]): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    await page.getByTestId("setup-steps-trigger").click();
    await expect(page.getByRole("dialog", { name: "Set up your assistant" })).toBeVisible();
    await page.getByTestId(`setup-tab-${tab}`).click();
    await fitDialog(page);
  },
}));

const row: ScreenRow = {
  screen: "setup-steps",
  design: "SetupSteps.dc.html",
  checklist: "SetupSteps.md",
  reference: "SetupSteps.png",
  route: CONNECT_ROUTE,
  states,
};

export default row;
