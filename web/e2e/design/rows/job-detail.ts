import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/JobDetail.dc.html: the account menu (desktop header) and the phone's accordions. The job is a
// fixture of the in-memory stand-in API (api-mock/fixtures/jobs.ts, index 9: an ATS job with a summary and an analysis, and no status yet (3 to 8 are seeded with one)).
export const JOB_ROUTE = "/en/jobs?id=00000000-0000-4000-8000-000000000009";
/** Fixture job 10: the stand-in gives questions to the odd fixture positions only (api-mock/reports.ts). */
const NO_QUESTIONS_ROUTE = "/en/jobs?id=00000000-0000-4000-8000-000000000010";
const kitLoaded = async (page: Page): Promise<void> => {
  await page.getByText("You meet", { exact: true }).waitFor({ state: "attached" });
};
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

const row: ScreenRow = {
  screen: "job-detail",
  design: "JobDetail.dc.html",
  checklist: "JobDetail.md",
  reference: "JobDetail.png",
  route: JOB_ROUTE,
  states: [
    {
      name: "default",
      prepare: async (page: Page): Promise<void> => {
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        await kitLoaded(page);
      },
    },
    {
      // The Apply kit and "Something wrong?" for a job whose source publishes no application questions (fixture job 10).
      name: "kitNoQuestions",
      prepare: async (page: Page): Promise<void> => {
        await page.goto(NO_QUESTIONS_ROUTE);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        if (isPhone(page)) await page.getByText("Apply kit", { exact: true }).click();
        await kitLoaded(page);
        await expect(page.getByText("Application questions (from the source)")).toHaveCount(0);
      },
    },
    {
      // The phone's Apply kit is an accordion, closed to begin with; this opens it on the job with questions.
      name: "kitOpen",
      prepare: async (page: Page): Promise<void> => {
        if (isPhone(page)) await page.getByText("Apply kit", { exact: true }).click();
        await kitLoaded(page);
        await expect(page.getByText("Application questions (from the source)")).toBeVisible();
      },
    },
    {
      // Discard with a reason through the dialog: the select reads Discarded and offers every status again.
      name: "discarded",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("combobox", { name: "Status" }).selectOption("discarded");
        await page.getByRole("radio", { name: "Salary too low" }).check();
        await page.getByRole("button", { name: "Discard", exact: true }).click();
        await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("discarded");
      },
    },
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page), "the account menu is the desktop header's; the phone has the menu drawer");
        await page.getByRole("button", { name: "Account" }).click();
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    {
      // The phone draws three accordions, Score breakdown open; this opens the other two.
      name: "allOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(!isPhone(page), "the accordions are the phone's");
        for (const name of ["From the posting", "Apply kit"]) {
          await page.getByText(name, { exact: true }).click();
        }
        await expect(page.locator("details[open]")).toHaveCount(3);
      },
    },
  ],
};

export default row;
