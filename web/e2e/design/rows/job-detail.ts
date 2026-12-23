import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/JobDetail.dc.html: the account menu (desktop header) and the phone's accordions. The job is a
// fixture of the in-memory stand-in API (api-mock/fixtures/jobs.ts, index 9: an ATS job with a summary and an analysis, and no status yet (3 to 8 are seeded with one)).
export const JOB_ROUTE = "/en/jobs?id=00000000-0000-4000-8000-000000000009";
/** Fixture job 10: the stand-in gives questions to the odd fixture positions only (api-mock/reports.ts). */
const NO_QUESTIONS_ROUTE = "/en/jobs?id=00000000-0000-4000-8000-000000000010";
/** Fixture job 11 is quoted in EUR (api-mock/fixtures/jobs.ts); the profile minimum is USD, so getJob converts it. */
const CONVERTED_ROUTE = "/en/jobs?id=00000000-0000-4000-8000-000000000011";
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
      // v1-59: the muted "≈ [currency] [min]–[max] per month · ECB rate of [date]" line under the published salary.
      // Not drawn in the render (maintainer 2026-12-23). The phone's "From the posting" accordion is opened first.
      name: "converted",
      prepare: async (page: Page): Promise<void> => {
        await page.goto(CONVERTED_ROUTE);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        if (isPhone(page)) await page.getByText("From the posting", { exact: true }).click();
        // The date's spaces are non-breaking (v1-62), which a regex's literal space does not match.
        await expect(page.getByText(/^≈ USD .+ per month · ECB rate of Dec\s22,\s2026$/)).toBeVisible();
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
      // v0-40: the kit's seniority, language and eligibility lines in Spanish, and the source line naming a board once.
      name: "kitEs",
      prepare: async (page: Page): Promise<void> => {
        await page.goto(JOB_ROUTE.replace("/en/", "/es/"));
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        if (isPhone(page)) await page.getByText("Kit de postulación", { exact: true }).click();
        await page.getByText("Cumples", { exact: true }).waitFor({ state: "attached" });
        await expect(page.getByText("Nivel Senior")).toBeVisible();
        await expect(page.getByText("Inglés C1")).toBeVisible();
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
    {
      // One report per person per job (maintainer, 2026-12-07): after a report that keeps the job in the lists, the
      // row says "You reported this job on [date]" and the button is disabled. Not drawn in the render.
      name: "reported",
      prepare: async (page: Page): Promise<void> => {
        await page.goto(NO_QUESTIONS_ROUTE);
        const reportButton = page.getByRole("button", { name: "Report this job" });
        // The dark capture runs this again in the same session, where the report is already filed.
        if (await reportButton.isEnabled()) {
          await reportButton.click();
          await page.getByRole("radio", { name: "Wrong salary" }).check();
          await page.getByRole("button", { name: "Send report" }).click();
        }
        await expect(page.getByRole("status").filter({ hasText: "You reported this job on" })).toBeVisible();
        await expect(reportButton).toBeDisabled();
      },
    },
  ],
};

export default row;
