import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Profile.dc.html: the seeded "user" (a saved profile and preferences). `saved` shows the status
// banner after "Save profile"; `skillAdd` the row "+ Add skill" opens; `paste` and `connect` the method tabs' cards (v0-31); `saveError` a save the API refuses, naming the field;
// `empty` the blank account, whose banner says nothing is saved yet.
const PROFILE_ROUTE = "/en/profile";

async function ready(page: Page, route: string = PROFILE_ROUTE): Promise<void> {
  await page.evaluate(() => {
    window.sessionStorage.removeItem("tl.profileDraft");
  });
  await page.goto(route);
  await page.waitForLoadState("networkidle");
  const heading =
    route === PROFILE_ROUTE
      ? page.getByRole("heading", { level: 2, name: "Your profile" })
      : page.getByRole("heading", { level: 2 }).first();
  await expect(heading).toBeVisible();
}

/** The paste box in es and pt (v0-37): the prompt is in the page's language. */
const pasteIn =
  (locale: string, method: string) =>
  async (page: Page): Promise<void> => {
    await ready(page, `/${locale}/profile`);
    await page.getByRole("radio", { name: method }).check();
    await expect(page.getByTestId("prompt-box")).toBeVisible();
  };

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
    { name: "pasteEs", prepare: pasteIn("es", "Pegar perfil") },
    { name: "pastePt", prepare: pasteIn("pt", "Colar perfil") },
    {
      name: "connect",
      prepare: async (page: Page): Promise<void> => {
        await ready(page);
        await page.getByRole("radio", { name: "Connect your AI" }).check();
        await expect(page.getByTestId("profile-connect-link")).toBeVisible();
      },
    },
    {
      // v0-42 (Profile.dc.html:46): the Upload CV card, whose button links to the AI run page.
      name: "upload",
      prepare: async (page: Page): Promise<void> => {
        await ready(page);
        await page.getByRole("radio", { name: "Upload CV" }).check();
        await expect(page.getByTestId("profile-upload-link")).toBeVisible();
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
