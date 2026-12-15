import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AIRun.dc.html and AIRunStates.dc.html: the page and its states, driven by the stand-in API's
// scenarios (`localStorage.tl.e2eAiRun`, api-mock/ai-run.ts). The review prompt (AIRun.dc.html:50-55) is v1-01.
async function scenario(page: Page, name: string): Promise<void> {
  await page.evaluate((value: string) => {
    window.localStorage.setItem("tl.e2eAiRun", value);
  }, name);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Monthly AI run" })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "Loading your AI run" })).toHaveCount(0);
}

function state(name: string, scenarioName: string, shows: string) {
  return {
    name,
    prepare: async (page: Page): Promise<void> => {
      await scenario(page, scenarioName);
      await expect(page.getByRole("main").getByText(shows).first()).toBeVisible();
    },
  };
}

const row: ScreenRow = {
  screen: "ai-run",
  design: "AIRun.dc.html",
  checklist: "AIRun.md",
  reference: "AIRun.png",
  route: "/en/ai-run",
  states: [
    // Consent given, nothing used: the consented card (disabled ticked box and its date) above the upload card.
    { name: "default" },
    // The upload card with a file picked: the drop zone gone, only the file name and "Remove file" (maintainer, 2026-12-11).
    {
      name: "file-chosen",
      prepare: async (page: Page): Promise<void> => {
        await page.getByLabel("Choose a file or drop it here").setInputFiles({
          name: "cv.pdf",
          mimeType: "application/pdf",
          buffer: Buffer.from("%PDF-1.4 stand-in"),
        });
        await expect(page.getByTestId("ai-run-file-name")).toHaveText("cv.pdf");
      },
    },
    // The render's cards 1 and 2 together: consent not given yet, the run button waiting for the tick.
    state("consent", "fresh", "Your consent"),
    // The render's cards 3 and 4 (results and vote) with the "used" card above them.
    state("used", "used", "Results"),
    {
      name: "voted",
      prepare: async (page: Page): Promise<void> => {
        await scenario(page, "used");
        await page.getByRole("button", { name: "AI", exact: true }).click();
        await expect(page.getByRole("button", { name: "AI", exact: true })).toHaveAttribute("aria-pressed", "true");
      },
    },
    // AIRunStates.dc.html, in the order the sheet draws them.
    state("budget", "paused", "AI features are paused until next month"),
    state("cooldown", "cooldown", "You can upload a new CV on"),
    state("correction", "correction", "Check what we read from your CV"),
    {
      name: "unreadable",
      prepare: async (page: Page): Promise<void> => {
        await scenario(page, "available");
        await page.getByLabel("Choose a file or drop it here").setInputFiles({
          name: "scanned.pdf",
          mimeType: "application/pdf",
          buffer: Buffer.from("%PDF-1.4"),
        });
        await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
        await expect(page.getByText("We couldn't read your CV")).toBeVisible();
      },
    },
    state("running", "running", "Reading your CV and ranking your matches…"),
    // No render: built from the same card (FR-021).
    state("unavailable", "unavailable", "AI is unavailable right now, try again later"),
    state("noMatches", "noMatches", "No matches to rank yet"),
    state("failed", "failed", "We couldn't finish your ranking"),
  ],
};

export default row;
