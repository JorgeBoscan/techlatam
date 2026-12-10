import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/OnboardingList.dc.html: step 3. The seeded "user" holds a profile and preferences, so the list
// is the mock's ranked jobs (the first three, through Today's job card). The design's pills and the "[N]" count
// need job fields and a total the contract does not carry; see OnboardingList.md.
const row: ScreenRow = {
  screen: "onboarding-list",
  design: "OnboardingList.dc.html",
  checklist: "OnboardingList.md",
  reference: "OnboardingList.png",
  route: "/en/onboarding/list",
  states: [
    { name: "default" },
    {
      // A connect account (profile source mcp): "Step 2 of 2", two segments, Back to step 1.
      name: "twoStep",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eSetProfile", "1");
        });
        await page.reload();
        await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 2 of 2");
        // The jobs, not the loading skeleton: the capture's height follows the finished page, in light and dark alike.
        await expect(page.getByTestId("onboarding-jobs")).toBeVisible();
      },
    },
  ],
};

export default row;
