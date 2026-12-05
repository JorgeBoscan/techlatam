import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// The shared UI primitives (web/src/components/ui). There is no gallery route: the primitives are judged on the
// pages that use them. Each state goes where its primitive lives, so a `prepare` may leave the row's route.
// Sources: TokenCreate.dc.html (dialog), Settings.dc.html and OnboardingPrefs.dc.html (inputs, selects; the switch has no built page in v0),
// Onboarding.dc.html (tag input), Today.dc.html (tabs), Applications.dc.html (segmented), TokenShown.dc.html.
// A modal fills the viewport, but the tool takes full-page shots and the page behind it is taller: pin the page to
// the viewport so the scrim covers the whole picture, as it does on screen.
async function pinToViewport(page: Page): Promise<void> {
  await page.addStyleTag({
    content: "body > div:has(main, footer) { max-height: 100vh !important; overflow: clip !important; }",
  });
}

async function openCreateDialog(page: Page): Promise<void> {
  await page.goto("/en/connect");
  await page.waitForLoadState("networkidle");
  await page.getByRole("button", { name: "Create a token" }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await pinToViewport(page);
}

async function openProfile(page: Page): Promise<void> {
  await page.goto("/en/profile");
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("textbox", { name: "Target titles" })).toBeVisible();
  // The form fills in from the stored profile after it loads; act only once it has.
  await expect(page.getByRole("textbox", { name: "City" })).toHaveValue(/\S/);
}

const row: ScreenRow = {
  screen: "primitives",
  design: "Settings.dc.html",
  checklist: "Primitives.md",
  reference: "Settings.png",
  route: "/en/settings",
  states: [
    { name: "default" },
    {
      name: "inputFocus",
      prepare: async (page: Page): Promise<void> => {
        await openProfile(page);
        await page.getByRole("textbox", { name: "City" }).focus();
        await page.keyboard.press("Tab");
        await page.keyboard.press("Shift+Tab");
      },
    },
    {
      name: "dialog",
      prepare: async (page: Page): Promise<void> => {
        await openCreateDialog(page);
      },
    },
    {
      name: "dialogFocus",
      prepare: async (page: Page): Promise<void> => {
        await openCreateDialog(page);
        await page.getByRole("dialog").getByRole("textbox").first().focus();
        await page.keyboard.press("Tab");
        await page.keyboard.press("Shift+Tab");
      },
    },
    {
      name: "tags",
      prepare: async (page: Page): Promise<void> => {
        await openProfile(page);
        const input = page.getByRole("textbox", { name: "Target titles" });
        await input.fill("Senior Backend Engineer");
        await input.press("Enter");
        await input.fill("Tech Lead");
        await input.press("Enter");
        await expect(page.getByRole("button", { name: "Remove Tech Lead" })).toBeVisible();
      },
    },
    {
      name: "menuOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen((page.viewportSize()?.width ?? 0) <= 640, "the header menus are desktop only; the phone has a drawer");
        await page.locator('button[aria-haspopup="menu"]').first().click();
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    {
      name: "segmented",
      prepare: async (page: Page): Promise<void> => {
        skipWhen((page.viewportSize()?.width ?? 0) <= 640, "the List/Board switch is not on the phone page");
        await page.goto("/en/applications");
        await page.waitForLoadState("networkidle");
        await expect(page.getByRole("tab", { name: "List" })).toBeVisible();
      },
    },
    {
      name: "tabs",
      prepare: async (page: Page): Promise<void> => {
        await page.goto("/en/today");
        await page.waitForLoadState("networkidle");
        await expect(page.getByRole("tab").first()).toBeVisible();
      },
    },
  ],
};

export default row;
