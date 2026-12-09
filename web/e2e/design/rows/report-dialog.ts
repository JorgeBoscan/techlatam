import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/ReportDialog.dc.html: the dialog "Report this job" opens on the job detail (fixture job 9). On a phone it
// is full screen (the render's `.tl-dlg` rules), like the discard dialog.
// The capture tool takes full-page screenshots, which drop a fixed dialog at 1440. Pinning the page to the viewport makes the
// full page the viewport, so the dialog is drawn where the render puts it.
const open = async (page: Page): Promise<void> => {
  await page.addStyleTag({ content: "html, body { height: 100vh; overflow: hidden; }" });
  await page.getByRole("button", { name: "Report this job" }).click();
  await expect(page.getByRole("dialog", { name: "Report this job" })).toBeVisible();
};

const row: ScreenRow = {
  screen: "report-dialog",
  design: "ReportDialog.dc.html",
  checklist: "ReportDialog.md",
  reference: "ReportDialog.png",
  route: "/en/jobs?id=00000000-0000-4000-8000-000000000009",
  states: [
    { name: "empty", prepare: open },
    {
      name: "problemChosen",
      prepare: async (page: Page): Promise<void> => {
        await open(page);
        await page.getByRole("radio", { name: "Wrong salary" }).check();
        await expect(page.getByRole("button", { name: "Send report" })).toBeEnabled();
      },
    },
  ],
};

export default row;
