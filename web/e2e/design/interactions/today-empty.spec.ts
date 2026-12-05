import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/TodayEmpty.dc.html on the built page, at 390 and 1440. The design page is a
// gallery of the special-state cards; the built page shows one at a time. Each card's buttons are its interactions.
// Reaching the states: see web/e2e/design/rows/today-empty.ts.
async function blankAccount(page: Page): Promise<void> {
  await page.goto("/en/today");
  await page.evaluate(() => {
    window.localStorage.setItem("tl.e2eRole", "admin");
  });
  await page.goto("/en/today?role_family=design&seniority=staff");
  await page.waitForLoadState("networkidle");
}

async function closeEveryJob(page: Page): Promise<void> {
  await page.goto("/en/today");
  await page.evaluate(() => {
    const ids = Array.from({ length: 45 }, (_, index) => `00000000-0000-4000-8000-${String(index).padStart(12, "0")}`);
    window.sessionStorage.setItem("tl.mockStatuses.user", JSON.stringify(ids.map((id) => [id, "rejected"])));
  });
  await page.reload();
  await page.waitForLoadState("networkidle");
}

test.describe("State: no profile yet", () => {
  test("shows the card with Set up profile and Connect your AI, each going where the design sends it", async ({
    page,
  }) => {
    await blankAccount(page);
    await expect(page.getByRole("heading", { name: "Set up your profile to see jobs", level: 2 })).toBeVisible();
    await expect(page.getByText("We rank jobs against your profile. It takes about 3 minutes")).toBeVisible();
    await expect(page.getByRole("link", { name: "Set up profile" })).toHaveAttribute("href", "/en/onboarding");
    await expect(
      page.getByTestId("profile-incomplete-slot").getByRole("link", { name: "Connect your AI" }),
    ).toHaveAttribute("href", "/en/connect");
    await page.getByRole("link", { name: "Set up profile" }).click();
    await expect(page).toHaveURL(/\/en\/onboarding/);
  });

  test("the buttons are 48 px high with radius 12 (as drawn)", async ({ page }) => {
    await blankAccount(page);
    const button = page.getByRole("link", { name: "Set up profile" });
    const box = await button.boundingBox();
    expect(Math.round(box?.height ?? 0)).toBe(48);
    expect(await button.evaluate((el) => getComputedStyle(el).borderTopLeftRadius)).toBe("12px");
  });
});

test.describe("State: no new matches today", () => {
  test("shows the three hints and the two buttons; See all matches opens All matches", async ({ page }) => {
    await closeEveryJob(page);
    await expect(page.getByRole("heading", { name: "Nothing new for you today", level: 2 })).toBeVisible();
    await expect(page.getByRole("listitem")).toHaveText([
      "Include hybrid jobs in your city",
      "Allow contractor roles",
      "Lower the minimum salary or include jobs without a published salary",
    ]);
    await expect(page.getByRole("link", { name: "Edit preferences" })).toHaveAttribute("href", "/en/profile");

    await page.getByRole("button", { name: "See all matches" }).click();
    await expect(page).toHaveURL(/tab=all/);
    await expect(page.getByRole("article").first()).toBeVisible();
  });
});

test.describe("State: loading", () => {
  test("shows three skeleton cards while the first page of a tab loads", async ({ page }) => {
    await page.goto("/en/today");
    await page.waitForLoadState("networkidle");
    await page.evaluate(() => {
      const real = window.setTimeout.bind(window);
      window.setTimeout = ((handler: TimerHandler, ms?: number, ...args: unknown[]) =>
        ms === 10 ? 0 : real(handler, ms, ...args)) as typeof window.setTimeout;
    });
    await page.getByRole("tab", { name: /^Saved/ }).click();
    await expect(page.locator("main [aria-hidden='true'].border-border")).toHaveCount(3);
    await expect(page.getByRole("article")).toHaveCount(0);
  });
});
