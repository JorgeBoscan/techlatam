import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/Settings.dc.html. The design's own states are the header's account menu (`acctOpen`, desktop) and
// the phone menu (`menuOpen`, the shell's); the content has no <sc-if> state. Built on top of it: the delete
// confirmation (no design draws it; it is built from the dialog primitive) and the page the deletion lands on.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

const row: ScreenRow = {
  screen: "settings",
  design: "Settings.dc.html",
  checklist: "Settings.md",
  reference: "Settings.png",
  route: "/en/settings",
  states: [
    { name: "default" },
    {
      // v0-42 (Privacy.dc.html:45-46): an account that has not consented yet; the "Monthly AI run" switch is off.
      name: "consentOff",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eAiRun", "fresh");
        });
        await page.reload();
        await expect(page.getByRole("switch", { name: "Monthly AI run" })).not.toBeChecked();
      },
    },
    {
      name: "deleteConfirm",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("button", { name: "Delete my account" }).click();
        await expect(page.getByRole("dialog")).toBeVisible();
        // Clicking the button scrolled it into view; the capture shows the dialog from the top of the page.
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
      },
    },
    {
      // The confirmation word typed: the red button is armed.
      name: "deleteConfirmReady",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("button", { name: "Delete my account" }).click();
        await page.getByRole("dialog").getByLabel("Type DELETE to confirm").fill("DELETE");
        await expect(page.getByTestId("delete-account-confirm")).toHaveAttribute("aria-disabled", "false");
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
      },
    },
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page), "the account menu is the desktop header's; the phone has the menu drawer");
        await page.getByRole("button", { name: /Account menu$/ }).click();
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    {
      // The farewell page the confirmed deletion navigates to; it is a separate route, so this state goes there.
      name: "accountDeleted",
      prepare: async (page: Page): Promise<void> => {
        await page.goto("/en/account-deleted");
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      },
    },
  ],
};

export default row;
