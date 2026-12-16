import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AIRunStates.dc.html: the two states the sheet has no card for (v1-01), built from its state card
// ("Used this month": a 12 px accent label, an 18 px card, a `flex 1 1 360px` text block with a 14 px muted sentence
// and the action to its right). Driven by the stand-in's scenarios (`localStorage.tl.e2eAiRun`, api-mock/ai-run.ts).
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

const NOT_YET = "Your AI run isn't available yet";

const row: ScreenRow = {
  screen: "ai-run-eligibility",
  design: "AIRunStates.dc.html",
  checklist: "AIRun.md",
  reference: "AIRunStates.png",
  route: "/en/ai-run",
  states: [
    // Each missing condition alone, then all three (the profile one carries the Finish onboarding link).
    state("not-yet-age", "notYetAge", NOT_YET),
    state("not-yet-onboarding", "notYetOnboarding", NOT_YET),
    state("not-yet-days", "notYetDays", NOT_YET),
    state("not-yet-all", "notYetAll", NOT_YET),
    state("no-matches-not-yet", "noMatchesNotYet", NOT_YET),
    state("try-tomorrow", "tryTomorrow", "Busy today"),
  ],
};

export default row;
