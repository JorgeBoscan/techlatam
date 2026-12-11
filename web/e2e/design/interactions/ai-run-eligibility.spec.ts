import { expect, type Page, test } from "@playwright/test";

// Interactions of the two states AIRunStates.dc.html has no card for: not yet available, and try again later. The
// stand-in API takes the scenario from `localStorage.tl.e2eAiRun`.
async function open(page: Page, scenario: string): Promise<void> {
  await page.addInitScript((value: string) => {
    window.localStorage.setItem("tl.e2eAiRun", value);
  }, scenario);
  await page.goto("/en/ai-run");
  await expect(page.getByRole("heading", { level: 1, name: "Monthly AI run" })).toBeVisible();
}

test.describe("ai-run eligibility", () => {
  test("not yet: the card explains and offers no upload and no run", async ({ page }) => {
    await open(page, "notYetAll");
    await expect(page.getByText("Your AI run isn't available yet")).toBeVisible();
    await expect(page.getByTestId("ai-run-upload")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Run this month's AI ranking" })).toHaveCount(0);
  });

  test("not yet, onboarding missing: Finish onboarding goes to onboarding", async ({ page }) => {
    await open(page, "notYetOnboarding");
    await page.getByRole("link", { name: "Finish onboarding" }).click();
    await expect(page).toHaveURL(/\/en\/onboarding$/);
  });

  test("try again later names the time it opens and has no control", async ({ page }) => {
    await open(page, "tryTomorrow");
    const card = page.getByTestId("ai-run-card-tryTomorrow");
    await expect(card.getByText(/Try again after \d/)).toBeVisible();
    await expect(card.getByRole("link")).toHaveCount(0);
    await expect(page.getByTestId("ai-run-upload")).toHaveCount(0);
  });
});
