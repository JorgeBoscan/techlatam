import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AIRun.dc.html:50-55, the service review card under the results. The render draws the unsent card
// (`offer`); `sent` and `locked` are the same card with the values filled in (maintainer-approved 2026-12-10, no
// render). The stand-in API picks the ranking (`tl.e2eAiRun`) and the review's state (`tl.e2eReview`).
function review(name: string) {
  return {
    name,
    prepare: async (page: Page): Promise<void> => {
      await page.goto("/en/ai-run");
      await page.evaluate((value: string) => {
        window.localStorage.setItem("tl.e2eAiRun", "used");
        window.localStorage.setItem("tl.e2eReview", value);
      }, name);
      await page.reload();
      await expect(page.getByTestId("ai-run-review")).toBeVisible();
      await page.evaluate(() => document.fonts.ready);
    },
  };
}

const row: ScreenRow = {
  screen: "ai-run-review",
  design: "AIRun.dc.html",
  checklist: "AIRunReview.md",
  reference: "AIRun.png",
  route: "/en/ai-run",
  states: [review("offer"), review("sent"), review("locked")],
};

export default row;
