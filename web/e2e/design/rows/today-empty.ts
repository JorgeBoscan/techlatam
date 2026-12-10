import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/TodayEmpty.dc.html: the special states of Today, one card each. The design page is a gallery
// of the four cards; the built page shows one at a time, as the user meets it. The mock reaches two of them:
//   noNew      every job already has a status, so the New tab is empty;
//   loading    the first fetch of a tab held open (the mock's 10 ms latency never fires).
// "State: no profile yet" has no state to reach since v0-36: an account without a complete profile is sent to
// onboarding (FR-012), never shown the card; interactions/today-empty.spec.ts pins that.
// "State: account paused" (Your account is paused, Resume) has no state to reach: see TodayEmpty.md.
// The mock has 45 fixture jobs, ids 00000000-0000-4000-8000-<index padded to 12> (api-mock/fixtures/jobs.ts).
const FIXTURE_JOBS = 45;

async function closeEveryJob(page: Page): Promise<void> {
  await page.evaluate((count) => {
    const ids = Array.from(
      { length: count },
      (_, index) => `00000000-0000-4000-8000-${String(index).padStart(12, "0")}`,
    );
    window.sessionStorage.setItem("tl.mockStatuses.user", JSON.stringify(ids.map((id) => [id, "closed"])));
  }, FIXTURE_JOBS);
  await page.reload();
  await page.waitForLoadState("networkidle");
}

const row: ScreenRow = {
  screen: "today-empty",
  design: "TodayEmpty.dc.html",
  checklist: "TodayEmpty.md",
  reference: "TodayEmpty.png",
  route: "/en/today",
  states: [
    {
      name: "noNew",
      prepare: async (page: Page): Promise<void> => {
        await closeEveryJob(page);
        await expect(page.getByRole("heading", { name: "Nothing new for you today" })).toBeVisible();
      },
    },
    {
      name: "loading",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          const real = window.setTimeout.bind(window);
          window.setTimeout = ((handler: TimerHandler, ms?: number, ...args: unknown[]) =>
            ms === 10 ? 0 : real(handler, ms, ...args)) as typeof window.setTimeout;
        });
        await page.getByRole("tab", { name: /^Saved/ }).click();
        await expect(page.locator("main [aria-hidden='true'].border-border").first()).toBeVisible();
      },
    },
  ],
};

export default row;
