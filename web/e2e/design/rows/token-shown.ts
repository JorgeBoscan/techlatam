import { expect, type Page } from "@playwright/test";

import type { ScreenRow, ScreenState } from "../lib/rows";
import { CONNECT_ROUTE, createToken, fitDialog } from "./connect";

// docs/design/pages/TokenShown.dc.html: `notCopied` / `copied` (the Copy token button) and one state per assistant tab
// (cDesktop, cCode, cCodex, cCursor, cOther). The page is driven through the mock token flow.
async function shown(page: Page, tab: string | undefined): Promise<void> {
  await createToken(page);
  if (tab !== undefined) await page.getByTestId(`setup-tab-${tab}`).click();
  await fitDialog(page);
}

const TABS = [
  ["cDesktop", "claudeDesktop"],
  ["cCode", "claudeCode"],
  ["cCodex", "codex"],
  ["cCursor", "cursor"],
  ["cOther", "other"],
] as const;

const states: ScreenState[] = [
  { name: "notCopied", prepare: (page: Page): Promise<void> => shown(page, undefined) },
  {
    name: "copied",
    prepare: async (page: Page): Promise<void> => {
      // The design captures run in a plain context: give the page a working clipboard to copy to.
      await page.evaluate(() => {
        Object.defineProperty(navigator, "clipboard", {
          value: { writeText: () => Promise.resolve() },
          configurable: true,
        });
      });
      await shown(page, undefined);
      await page.getByRole("button", { name: "Copy token", exact: true }).click();
      await expect(page.getByRole("button", { name: "Copied", exact: true })).toBeVisible();
    },
  },
  ...TABS.map(([name, tab]): ScreenState => ({ name, prepare: (page: Page): Promise<void> => shown(page, tab) })),
];

const row: ScreenRow = {
  screen: "token-shown",
  design: "TokenShown.dc.html",
  checklist: "TokenShown.md",
  reference: "TokenShown.png",
  route: CONNECT_ROUTE,
  states,
};

export default row;
