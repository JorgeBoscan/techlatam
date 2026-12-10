import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { addTags, openAsBlankAccount } from "./onboarding";

// docs/design/pages/OnboardingPrefs.dc.html: step 2, reached as the blank account. `filled` draws the design's
// values (Chile, Santiago, Remote, Employee and Contractor, "PHP"); `invalidSalary` and `countryRequired` are the two
// errors the page can show that the design does not (a message under the field, from the design system's Field).
const open = (page: Page): Promise<void> => openAsBlankAccount(page, "/en/onboarding/preferences");

const row: ScreenRow = {
  screen: "onboarding-prefs",
  design: "OnboardingPrefs.dc.html",
  checklist: "OnboardingPrefs.md",
  reference: "OnboardingPrefs.png",
  route: "/en/onboarding/preferences",
  states: [
    { name: "default", prepare: open },
    {
      name: "filled",
      prepare: async (page: Page): Promise<void> => {
        await open(page);
        await page.getByLabel("Country you live in").selectOption({ label: "Chile" });
        await page.getByLabel("City (for hybrid and on-site jobs)").fill("Santiago");
        await page.getByRole("checkbox", { name: "Remote" }).check();
        await page.getByRole("checkbox", { name: "Employee" }).check();
        await page.getByRole("checkbox", { name: "Contractor" }).check();
        await page.getByLabel("Minimum salary").fill("4000");
        await addTags(page, "Exclude jobs mentioning (optional)", ["PHP"]);
      },
    },
    {
      name: "noSalaryOff",
      prepare: async (page: Page): Promise<void> => {
        await open(page);
        await page.getByRole("checkbox", { name: "Also show jobs that don't publish a salary" }).uncheck();
      },
    },
    {
      name: "invalidSalary",
      prepare: async (page: Page): Promise<void> => {
        await open(page);
        await page.getByLabel("Minimum salary").fill("lots");
        await expect(page.getByText("The amount must be between")).toBeVisible();
      },
    },
    {
      // The country chosen, no work mode: the message in the Field style under the Work modes group (no outline).
      name: "workModesRequired",
      prepare: async (page: Page): Promise<void> => {
        await open(page);
        await page.getByLabel("Country you live in").selectOption({ label: "Chile" });
        await page.getByTestId("preferences-submit").click();
        await expect(page.getByText("Choose at least one work mode.")).toBeVisible();
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
      },
    },
    {
      name: "countryRequired",
      prepare: async (page: Page): Promise<void> => {
        await open(page);
        await page.getByTestId("preferences-submit").click();
        await expect(page.getByText("Choose the country you live in.")).toBeVisible();
        // Continue scrolled the page; back to the top so the sticky header is drawn where the other states draw it.
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
      },
    },
  ],
};

export default row;
