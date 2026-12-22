import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { openAsBlankAccount } from "./onboarding";

// docs/design/pages/CvUpload.dc.html: onboarding's "Upload your CV" card, one `<sc-if>` per state (consent, choose,
// reading, done, badfile, failed, budget). The built page is onboarding step 1 with the fourth method chosen; the
// stand-in's scenarios (`localStorage.tl.e2eAiRun`) set the consent and the pause, `tl.e2eCvRead` forces a refusal of the
// read (api-mock/ai-run.ts). Maintainer deviations from the render: TXT accepted, the AI run page's consent wording, the
// consent line links to the Privacy center, and the paused card is one neutral card with no date (no "Paused this month" chip).
const CARD = "onboarding-cv";
const FILE = { name: "cv.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF stand-in") };

/** Opens the card as the blank account, with the AI run scenario (and a forced read refusal) set before the page loads. */
async function open(page: Page, scenario: string, refusal?: string): Promise<void> {
  await page.addInitScript(
    ([name, forced]) => {
      window.localStorage.setItem("tl.e2eAiRun", name);
      if (forced) window.localStorage.setItem("tl.e2eCvRead", forced);
    },
    [scenario, refusal ?? ""] as const,
  );
  await openAsBlankAccount(page, "/en/onboarding?method=upload");
  await expect(page.getByTestId(CARD)).toBeVisible();
}

/** Chooses the file and presses "Read my CV". */
async function read(page: Page): Promise<void> {
  await page.getByLabel(/Choose your CV/).setInputFiles(FILE);
  await page.getByRole("button", { name: "Read my CV" }).click();
}

/** A state reached by reading a file under `scenario`, with `refusal` forced; `shows` is what must be on the card. */
function afterRead(name: string, how: { scenario: string; refusal?: string; shows: string; reducedMotion?: boolean }) {
  return {
    name,
    reducedMotion: how.reducedMotion ?? false,
    prepare: async (page: Page): Promise<void> => {
      await open(page, how.scenario, how.refusal);
      await read(page);
      await expect(page.getByTestId(CARD).getByText(how.shows).first()).toBeVisible();
    },
  };
}

const row: ScreenRow = {
  screen: "cv-upload",
  design: "CvUpload.dc.html",
  checklist: "CvUpload.md",
  // The sheet's own pictures are in docs/design/screenshots/cv-upload/; the guard needs one reference in each of the
  // four standard folders, so the onboarding page's stands in and the checklist names the per-state pictures.
  reference: "Onboarding.png",
  route: "/en/onboarding?method=upload",
  states: [
    {
      name: "default",
      prepare: async (page: Page): Promise<void> => {
        await open(page, "available");
        await expect(page.getByRole("button", { name: "Read my CV" })).toBeVisible();
      },
    },
    {
      name: "cv-consent",
      prepare: async (page: Page): Promise<void> => {
        await open(page, "fresh");
        await expect(page.getByRole("heading", { name: "First, your consent" })).toBeVisible();
      },
    },
    {
      name: "cv-consent-ticked",
      prepare: async (page: Page): Promise<void> => {
        await open(page, "fresh");
        await page.getByTestId(CARD).getByRole("checkbox").check();
        await expect(page.getByTestId(CARD).getByRole("button", { name: "Continue" })).toBeEnabled();
      },
    },
    {
      name: "cv-choose-file",
      prepare: async (page: Page): Promise<void> => {
        await open(page, "available");
        await page.getByLabel(/Choose your CV/).setInputFiles(FILE);
        await expect(page.getByTestId(CARD).getByText("cv.pdf")).toBeVisible();
      },
    },
    afterRead("cv-reading", { scenario: "slowCv", shows: "Reading your CV" }),
    afterRead("cv-reading-reduced", { scenario: "slowCv", shows: "Reading your CV", reducedMotion: true }),
    afterRead("cv-done", { scenario: "available", shows: "Profile filled. Check the fields below." }),
    {
      name: "cv-badfile",
      prepare: async (page: Page): Promise<void> => {
        await open(page, "available");
        await page
          .getByLabel(/Choose your CV/)
          .setInputFiles({ name: "photo.png", mimeType: "image/png", buffer: Buffer.from("x") });
        await expect(page.getByRole("alert").getByText("We can’t read this file")).toBeVisible();
      },
    },
    afterRead("cv-failed", { scenario: "available", refusal: "500:internal", shows: "We couldn’t read your CV" }),
    afterRead("cv-failed-used", { scenario: "available", refusal: "403:used", shows: "We couldn’t read your CV" }),
    {
      name: "cv-paused",
      prepare: async (page: Page): Promise<void> => {
        await open(page, "paused");
        await expect(page.getByText("CV reading is paused right now")).toBeVisible();
      },
    },
  ],
};

export default row;
