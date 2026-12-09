import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Profile.dc.html: the seeded "user" (a saved profile and preferences). `saved` shows the status
// banner after "Save profile"; `skillAdd` the row "+ Add skill" opens; `paste` and `connect` the method tabs' cards (v0-31); `saveError` a save the API refuses, naming the field;
// `empty` the blank account, whose banner says nothing is saved yet.
const PROFILE_ROUTE = "/en/profile";

async function ready(page: Page): Promise<void> {
  await page.evaluate(() => {
    window.sessionStorage.removeItem("tl.profileDraft");
  });
  await page.goto(PROFILE_ROUTE);
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("heading", { level: 2, name: "Your profile" })).toBeVisible();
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
      name: "paste",
      prepare: async (page: Page): Promise<void> => {
        await ready(page);
        await page.getByRole("radio", { name: "Paste a profile" }).check();
        await expect(page.getByTestId("prompt-box")).toBeVisible();
      },
    },
    {
      name: "connect",
      prepare: async (page: Page): Promise<void> => {
        await ready(page);
        await page.getByRole("radio", { name: "Connect your AI" }).check();
        await expect(page.getByTestId("profile-connect-link")).toBeVisible();
      },
    },
    {
      name: "saveError",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eRefuseProfile", "1");
        });
        await ready(page);
        await page.getByRole("button", { name: "Save profile" }).click();
        await expect(page.getByTestId("profile-issues")).toBeVisible();
        await page.evaluate(() => {
          window.localStorage.removeItem("tl.e2eRefuseProfile");
        });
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
