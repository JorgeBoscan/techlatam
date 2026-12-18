import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/Tailoring.dc.html: the result as drawn, and the states the render does not draw (built from the AI
// run's cards). The stand-in API's scenarios (`localStorage.tl.e2eTailor`, api-mock/tailor.ts) drive each one.
const JOB = "00000000-0000-4000-8000-000000000005";

const FLAG = "tl.e2eTailor";

async function scenario(page: Page, name: string): Promise<void> {
  await page.evaluate(
    ([key, value]) => {
      window.localStorage.setItem(key, value);
    },
    [FLAG, name] as const,
  );
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Tailor your CV" })).toBeVisible();
}

function state(name: string, scenarioName: string, shows: string) {
  return {
    name,
    prepare: async (page: Page): Promise<void> => {
      await scenario(page, scenarioName);
      await expect(page.getByRole("main").getByText(shows).first()).toBeVisible();
    },
  };
}

const row: ScreenRow = {
  screen: "tailoring",
  design: "Tailoring.dc.html",
  checklist: "Tailoring.md",
  reference: "Tailoring.png",
  route: `/en/tailor?id=${JOB}`,
  states: [
    // The result: consent given, a CV stored, nothing used; the page ran the tailoring on arrival.
    state("default", "ok", "Made by AI"),
    // Not drawn: built from the AI run's consent card.
    state("consent", "no_consent", "I agree to my CV content being processed this way"),
    state("used", "used", "You've used this month's tailorings"),
    state("budget", "budget", "AI features are paused until next month"),
    state("paused", "paused", "AI features are paused"),
    state("no-cv", "no_cv", "Tailoring needs your CV content"),
    state("error", "error", "CV tailoring is unavailable right now, try again later"),
    {
      // The state could not be read at all: the line and its retry.
      name: "state-error",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate((key) => {
          window.localStorage.setItem(key, "ok");
          window.localStorage.setItem("tl.e2eTailorStateFails", "1");
        }, FLAG);
        await page.reload();
        await expect(page.getByText("We couldn't load your tailoring. Try again.")).toBeVisible();
      },
    },
    {
      // The run in flight (up to 30 s on the real server): the stand-in answers in 10 ms, so the page's timers are held.
      name: "loading",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate((key) => {
          window.localStorage.setItem(key, "ok");
        }, FLAG);
        // Time starts frozen: nothing the page scheduled fires until the clock is run.
        const start = new Date("2026-12-01T00:00:00Z");
        await page.clock.install({ time: start });
        await page.clock.pauseAt(new Date(start.getTime() + 1000));
        await page.reload();
        // Each request the stand-in answers takes 10 ms of that clock (the session, then the state): step until the state is
        // read and the tailoring it started is waiting for its own 10 ms.
        const loading = page.getByText("Tailoring your CV for this job…");
        for (let step = 0; step < 20 && !(await loading.isVisible()); step += 1) {
          await page.clock.runFor(10);
          await loading.waitFor({ timeout: 300 }).catch(() => undefined);
        }
        await expect(page.getByText("Tailoring your CV for this job…")).toBeVisible();
      },
    },
  ],
};

export default row;
