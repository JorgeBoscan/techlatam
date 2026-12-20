import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/Privacy.dc.html. The design's own states are the header's account menu (`acctOpen`, desktop) and
// the phone menu (the shell's); the content has no <sc-if> state. Built on top of it, from the same tokens and styles:
//   withdrawn      the AI run consent turned off in the page: its history row says "Withdrawn" (no render draws it)
//   empty          an account that never consented: all three history rows read "Not granted", with two dashes
//   historyError   tl.e2eConsentsFail = 1: `GET /v1/me/consents` answers 500 (the stand-in, src/lib/api-mock/consents.ts)
//   deleteConfirm  the typed-DELETE dialog (no render draws it)
//   contactFilled the contact-detail card with every field typed and saved on this device (v1-37)
//   tailoringOn   the CV tailoring switch turned on: its history row says "Granted" (v1-37; the default has it off)
//   statisticsOn  the CV statistics switch turned on: its history row says "Granted" (v1-45; the default has it off)
//   paused        Pause pressed (v1-39): the paused banner above the page and the card in its paused state, with Resume
//                 (no render draws either: built from the design system)
// The default is the stand-in's account with the AI run consent given and CV tailoring off, the Pause card drawn
// (Privacy.dc.html:49), and the CV statistics switch (`t3`) off, as drawn.
const AI_RUN_SWITCH = { name: "Monthly AI run" };
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

const row: ScreenRow = {
  screen: "privacy",
  design: "Privacy.dc.html",
  checklist: "Privacy.md",
  reference: "Privacy.png",
  route: "/en/privacy-center",
  states: [
    { name: "default" },
    {
      name: "contactFilled",
      prepare: async (page: Page): Promise<void> => {
        const fields = {
          Name: "Ana Sample Quispe",
          Email: "ana.quispe@example.com",
          Phone: "+51 999 888 777",
          City: "Arequipa",
          "Profile links": "https://github.com/anaquispe https://example.com/in/anaquispe",
        };
        for (const [label, value] of Object.entries(fields))
          await page.getByRole("textbox", { name: label }).fill(value);
        await page.getByRole("button", { name: "Save on this device" }).click();
        await expect(page.getByRole("status").filter({ hasText: "saved on this device" })).toBeVisible();
      },
    },
    {
      name: "tailoringOn",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("switch", { name: "CV tailoring" }).click();
        await expect(page.getByRole("switch", { name: "CV tailoring" })).toBeChecked();
        await expect(
          page.getByRole("row", { name: /^CV tailoring/ }).getByRole("cell", { name: "Granted" }),
        ).toBeVisible();
      },
    },
    {
      name: "statisticsOn",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("switch", { name: "CV statistics" }).click();
        await expect(page.getByRole("switch", { name: "CV statistics" })).toBeChecked();
        await expect(
          page.getByRole("row", { name: /^CV statistics/ }).getByRole("cell", { name: "Granted" }),
        ).toBeVisible();
        await expect(
          page.getByRole("row", { name: /^CV statistics/ }).getByRole("cell", { name: "cv-statistics-2026-12" }),
        ).toBeVisible();
      },
    },
    {
      name: "withdrawn",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("switch", AI_RUN_SWITCH).click();
        await expect(page.getByRole("switch", AI_RUN_SWITCH)).not.toBeChecked();
        await expect(page.getByRole("cell", { name: "Withdrawn" })).toBeVisible();
      },
    },
    {
      name: "paused",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("button", { name: "Pause", exact: true }).click();
        await expect(page.getByTestId("paused-banner")).toBeVisible();
        await expect(page.getByText("Your account is paused. Nothing is processed until you resume.")).toBeVisible();
        // The click scrolled to the card; the full-page capture starts from the top.
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
      },
    },
    {
      name: "empty",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eAiRun", "fresh");
        });
        await page.reload();
        await expect(page.getByRole("switch", AI_RUN_SWITCH)).not.toBeChecked();
        await expect(page.getByRole("cell", { name: "Not granted" })).toHaveCount(3);
      },
    },
    {
      name: "historyError",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eConsentsFail", "1");
        });
        await page.reload();
        // The query client retries a failed read three times (1, 2, 4 s) before the card gives up.
        await expect(page.locator("main").getByRole("alert")).toContainText("We couldn’t load your consent history.", {
          timeout: 15_000,
        });
      },
    },
    {
      name: "deleteConfirm",
      prepare: async (page: Page): Promise<void> => {
        await page.getByRole("button", { name: "Delete my account" }).click();
        await expect(page.getByRole("dialog")).toBeVisible();
        // Clicking the button scrolled it into view; the capture shows the dialog from the top of the page.
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
      },
    },
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page), "the account menu is the desktop header's; the phone has the menu drawer");
        await page.getByRole("button", { name: /Account menu$/ }).click();
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
  ],
};

export default row;
