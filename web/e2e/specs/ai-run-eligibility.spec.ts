// The AI run's abuse controls (v1-01): the "not yet" card with each missing condition alone and all three, and the
// "try tomorrow" card. At phone and desktop size (the two projects in playwright.config.ts), against the in-memory
// stand-in; `localStorage.tl.e2eAiRun` picks the scenario (api-mock/ai-run.ts). Measurements against the renders'
// styles: web/e2e/design/rows/ai-run-eligibility.ts.
import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

async function scenario(page: Page, name: string): Promise<void> {
  await page.addInitScript((value: string) => {
    window.localStorage.setItem("tl.e2eAiRun", value);
  }, name);
}

async function expectClosedRun(page: Page): Promise<void> {
  const main = page.getByRole("main");
  await expect(main.getByTestId("ai-run-upload")).toHaveCount(0);
  await expect(main.getByRole("button", { name: "Run this month's AI ranking" })).toHaveCount(0);
  await expect(main.getByTestId("ai-run-consent")).toHaveCount(0);
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);
  await expectTouchTargets(page);
}

const NOT_YET: readonly { scenario: string; lines: string[]; onboarding: boolean }[] = [
  { scenario: "notYetAge", lines: ["Account age: 3 of 7 days · days left: 4"], onboarding: false },
  { scenario: "notYetOnboarding", lines: ["Set up your profile and preferences."], onboarding: true },
  { scenario: "notYetDays", lines: ["Days you used TechLatam: 1 of 2"], onboarding: false },
  {
    scenario: "notYetAll",
    lines: [
      "Account age: 3 of 7 days · days left: 4",
      "Set up your profile and preferences.",
      "Days you used TechLatam: 1 of 2",
    ],
    onboarding: true,
  },
];

test.describe("not yet: the account does not meet the conditions", () => {
  for (const state of NOT_YET) {
    test(`${state.scenario}: one line per missing condition and no way to run`, async ({ page }) => {
      await scenario(page, state.scenario);
      await page.goto("/en/ai-run");
      const card = page.getByTestId("ai-run-card-notYet");
      await expect(card.getByText("Your AI run isn't available yet")).toBeVisible();
      await expect(card.getByRole("listitem")).toHaveText(state.lines);
      await expect(card.getByRole("link", { name: "Finish onboarding" })).toHaveCount(state.onboarding ? 1 : 0);
      await expectClosedRun(page);
    });
  }

  test("Finish onboarding goes to the first onboarding step", async ({ page }) => {
    await scenario(page, "notYetOnboarding");
    // The blank "admin" account (no profile): the seeded user has a finished profile, so onboarding's own guard would
    // send it on to Today as soon as its session has settled, and this URL would only be seen if the check won the race.
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.e2eRole", "admin");
    });
    await page.goto("/en/ai-run");
    await page.getByRole("link", { name: "Finish onboarding" }).click();
    await expect(page).toHaveURL(/\/en\/onboarding$/);
    await expect(page.getByTestId("onboarding-progress-text")).toBeVisible();
  });
});

test("no matches and an unfinished profile: the not-yet card with its conditions and no CV upload", async ({
  page,
}) => {
  await scenario(page, "noMatchesNotYet");
  await page.goto("/en/ai-run");
  const card = page.getByTestId("ai-run-card-notYet");
  await expect(card.getByText("Your AI run isn't available yet")).toBeVisible();
  await expect(card.getByRole("listitem")).toHaveText(["Set up your profile and preferences."]);
  await expect(page.getByRole("main").locator("input[type=file]")).toHaveCount(0);
  await expectClosedRun(page);
});

test("try tomorrow: the daily cap for new accounts is full, the card says when it opens and nothing can run", async ({
  page,
}) => {
  await scenario(page, "tryTomorrow");
  await page.goto("/en/ai-run");
  const card = page.getByTestId("ai-run-card-tryTomorrow");
  await expect(card.getByText(/Try again after \d/)).toBeVisible();
  await expect(card.getByText(/It opens again at \d/)).toBeVisible();
  await expect(card.getByRole("link")).toHaveCount(0);
  await expectClosedRun(page);
});
