import { expect, type Page, test } from "@playwright/test";

// Interactions of the service review card, docs/design/pages/AIRun.dc.html:50-55 (the unsent card); `sent` and
// `locked` have no render (maintainer-approved 2026-12-10). The stand-in API takes the review's state from
// `localStorage.tl.e2eReview`.
async function open(page: Page, review: string): Promise<void> {
  await page.addInitScript((value: string) => {
    window.localStorage.setItem("tl.e2eAiRun", "used");
    window.localStorage.setItem("tl.e2eReview", value);
  }, review);
  await page.goto("/en/ai-run");
  await expect(page.getByTestId("ai-run-review")).toBeVisible();
}

test.describe("ai-run review card", () => {
  test("a rating is required: Send review without one says so and sends nothing", async ({ page }) => {
    await open(page, "offer");
    await page.getByRole("button", { name: "Send review" }).click();
    await expect(page.getByText("Choose a rating from 1 to 5 stars.")).toBeVisible();
  });

  test("choosing a star and sending shows the sent line and the Update review button", async ({ page }) => {
    await open(page, "offer");
    const card = page.getByTestId("ai-run-review");
    await card.getByLabel("4 stars").check();
    await card.getByRole("textbox").fill("Useful ranking.");
    await card.getByRole("button", { name: "Send review" }).click();
    await expect(card.getByText("Sent. You can change it this month.")).toBeVisible();
    await expect(card.getByRole("button", { name: "Update review" })).toBeVisible();
  });

  test("Not now hides the card", async ({ page }) => {
    await open(page, "offer");
    await page.getByRole("button", { name: "Not now" }).click();
    await expect(page.getByTestId("ai-run-review")).toHaveCount(0);
  });

  test("a locked review is read-only: the chosen star stays marked and nothing can be sent", async ({ page }) => {
    await open(page, "locked");
    const card = page.getByTestId("ai-run-review");
    await expect(card.getByText(/Your review is locked/)).toBeVisible();
    await expect(card.getByRole("radio", { checked: true })).toHaveCount(1);
    await expect(card.getByRole("button", { name: /Send review|Update review/ })).toHaveCount(0);
  });
});
