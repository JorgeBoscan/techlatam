import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/DiscardDialog.dc.html: the dialog the job's Status control opens on "Discarded" (the card's "Discard…"
// button opens the same one). On a phone it is full screen (the render's `.tl-dlg` rules).
const DIALOG = "Discard this job";
const row: ScreenRow = {
  screen: "discard-dialog",
  design: "DiscardDialog.dc.html",
  checklist: "DiscardDialog.md",
  reference: "DiscardDialog.png",
  route: "/en/jobs?id=00000000-0000-4000-8000-000000000009",
  states: [
    {
      name: "open",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("combobox", { name: "Status" }).selectOption("discarded");
        await expect(page.getByRole("dialog", { name: DIALOG })).toBeVisible();
      },
    },
    {
      name: "missingReason",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("combobox", { name: "Status" }).selectOption("discarded");
        await page.getByRole("button", { name: "Discard", exact: true }).click();
        await expect(page.getByText("Choose a reason")).toBeVisible();
        await expect(page.getByRole("dialog", { name: DIALOG })).toBeVisible();
      },
    },
    {
      name: "reasonChosen",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("combobox", { name: "Status" }).selectOption("discarded");
        await page.getByRole("radio", { name: "Not my role" }).check();
        await expect(page.getByRole("radio", { name: "Not my role" })).toBeChecked();
        await expect(page.getByRole("dialog", { name: DIALOG })).toBeVisible();
      },
    },
  ],
};

export default row;
