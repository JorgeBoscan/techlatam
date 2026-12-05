import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Profile.dc.html: the seeded "user" (a saved profile and preferences). `saved` shows the status
// banner after "Save profile"; `skillAdd` the row "+ Add skill" opens; `pasteOpen` the card "Paste JSON" opens;
// `empty` the blank account, whose banner says nothing is saved yet.
const PROFILE_ROUTE = "/en/profile";

async function ready(page: Page): Promise<void> {
  await page.evaluate(() => {
    window.sessionStorage.removeItem("tl.profileDraft");
  });
  await page.goto(PROFILE_ROUTE);
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("heading", { level: 2, name: "From your CV" })).toBeVisible();
}

const row: ScreenRow = {
  screen: "profile",
  design: "Profile.dc.html",
  checklist: "Profile.md",
  reference: "Profile.png",
  route: PROFILE_ROUTE,
  states: [
    { name: "default", prepare: ready },
    {
      name: "saved",
      prepare: async (page: Page): Promise<void> => {
        await ready(page);
        await page.getByRole("button", { name: "Save profile" }).click();
        await expect(page.getByTestId("profile-status")).toContainText("Saved");
      },
    },
    {
      name: "skillAdd",
      prepare: async (page: Page): Promise<void> => {
        await ready(page);
        await page.getByRole("button", { name: "+ Add skill" }).click();
        await expect(page.getByLabel("Skill", { exact: true })).toBeVisible();
      },
    },
    {
      name: "pasteOpen",
      prepare: async (page: Page): Promise<void> => {
        await ready(page);
        await page.getByRole("button", { name: "Paste JSON" }).click();
        await expect(page.getByTestId("profile-paste-card")).toBeVisible();
      },
    },
    {
      name: "empty",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eRole", "admin");
          window.sessionStorage.removeItem("tl.profileDraft");
        });
        await page.goto(PROFILE_ROUTE);
        await page.waitForLoadState("networkidle");
        await expect(page.getByTestId("profile-status")).toContainText("Nothing saved yet");
      },
    },
  ],
};

export default row;
