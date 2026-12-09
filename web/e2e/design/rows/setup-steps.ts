import { expect, type Page } from "@playwright/test";

import type { ScreenRow, ScreenState } from "../lib/rows";
import { CONNECT_ROUTE, fitDialog } from "./connect";

// docs/design/pages/SetupSteps.dc.html: the placeholder variant, one state per assistant tab (the token option), plus
// the sign-in option, which the render does not show (built from the same segmented control and code block).
const TABS = [
  ["cDesktop", "claudeDesktop"],
  ["cCode", "claudeCode"],
  ["cCodex", "codex"],
  ["cCursor", "cursor"],
  ["cOther", "other"],
] as const;

// The sign-in option (FR-016) is in these three tabs; the dialog opens on it, so the token states switch first.
const WITH_SIGN_IN = new Set<string>(["claudeDesktop", "codex", "other"]);

function prepareTab(tab: string, mode: "signIn" | "token") {
  return async (page: Page): Promise<void> => {
    await page.getByTestId("setup-steps-trigger").click();
    await expect(page.getByRole("dialog", { name: "Set up your assistant" })).toBeVisible();
    await page.getByTestId(`setup-tab-${tab}`).click();
    if (WITH_SIGN_IN.has(tab)) await page.getByTestId(`setup-mode-${mode}-${tab}`).click();
    await fitDialog(page);
  };
}

const states: ScreenState[] = [
  ...TABS.map(([name, tab]): ScreenState => ({ name, prepare: prepareTab(tab, "token") })),
  // The new option: "Sign in (URL only)" in the three tabs that offer it.
  { name: "signInDesktop", prepare: prepareTab("claudeDesktop", "signIn") },
  { name: "signInCodex", prepare: prepareTab("codex", "signIn") },
  { name: "signInOther", prepare: prepareTab("other", "signIn") },
];

const row: ScreenRow = {
  screen: "setup-steps",
  design: "SetupSteps.dc.html",
  checklist: "SetupSteps.md",
  reference: "SetupSteps.png",
  route: CONNECT_ROUTE,
  states,
};

export default row;
