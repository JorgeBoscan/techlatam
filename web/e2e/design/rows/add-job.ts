import { expect, type Locator, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/AddJob.dc.html: the dialog, empty. The four states the render does not draw (maintainer-approved
// 2026-12-05) are driven through the stand-in API's e2e switches (api-mock/added-jobs.ts):
//   field-errors   submit with nothing typed;
//   limit-reached  tl.e2eAddedToday = 10, the user's daily limit;
//   server-error   tl.e2eAddJobFail = 1, the next add answers 500; every input is kept.
export const ADD_JOB_ROUTE = "/en/add-job?from=today";

export const VALID = { link: "https://example.org/jobs/123", company: "Acme", title: "Backend Engineer" };

export async function dialogOf(page: Page): Promise<Locator> {
  const dialog = page.getByRole("dialog", { name: "Add a job from anywhere" });
  await expect(dialog).toBeVisible();
  return dialog;
}

export async function fillRequired(page: Page): Promise<void> {
  await page.getByLabel("Link to the posting").fill(VALID.link);
  await page.getByLabel("Company").fill(VALID.company);
  await page.getByLabel("Job title").fill(VALID.title);
}

const ADD = "Add to my list";
const REQUIRED = "This field is required.";

const row: ScreenRow = {
  screen: "add-job",
  design: "AddJob.dc.html",
  checklist: "AddJob.md",
  reference: "AddJob.png",
  route: ADD_JOB_ROUTE,
  states: [
    {
      name: "default",
      prepare: async (page: Page): Promise<void> => {
        await dialogOf(page);
        await expect(page.getByTestId("add-job-counter")).toContainText("0 of 10 added today.");
      },
    },
    {
      name: "field-errors",
      prepare: async (page: Page): Promise<void> => {
        await dialogOf(page);
        await page.getByRole("button", { name: ADD }).click();
        await expect(page.getByText(REQUIRED)).toHaveCount(3);
      },
    },
    {
      name: "limit-reached",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eAddedToday", "10");
        });
        await page.reload();
        await dialogOf(page);
        await expect(page.getByTestId("add-job-counter")).toContainText("You've added 10 of 10 today.");
        await expect(page.getByRole("button", { name: ADD })).toBeDisabled();
      },
    },
    {
      name: "server-error",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.removeItem("tl.e2eAddedToday");
          window.localStorage.setItem("tl.e2eAddJobFail", "1");
        });
        await page.reload();
        await dialogOf(page);
        await fillRequired(page);
        await page.getByRole("button", { name: ADD }).click();
        await expect(page.getByRole("alert")).toContainText("We couldn't add this job.");
      },
    },
  ],
};

export default row;
