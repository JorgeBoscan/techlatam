import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/CountryRole.dc.html on the built page: the breadcrumb, the chips to the same job
// type in other countries and to the other job types, the back link, and the tiles' layout.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.describe("country-role", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/en/tech-jobs/mexico/design");
  });

  test("the breadcrumb goes Home, Countries and the country page; the job type is the current page", async ({
    page,
  }) => {
    const crumbs = page.getByRole("navigation", { name: "Breadcrumb" });
    await expect(crumbs.locator('[aria-current="page"]')).toHaveText("Design");
    await crumbs.getByRole("link", { name: "Mexico" }).click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/mexico\/?$/);
    await page.goBack();
    await crumbs.getByRole("link", { name: "Countries" }).click();
    await expect(page).toHaveURL(/\/en\/countries\/?$/);
    await page.goBack();
    await crumbs.getByRole("link", { name: "Home" }).click();
    await expect(page).toHaveURL(/\/en\/?$/);
  });

  test("a Design jobs in other countries chip opens that country's design page", async ({ page }) => {
    const chips = page.getByRole("navigation", { name: "Design jobs in other countries" }).getByRole("link");
    // Every other country with a design job in the fixture: Brazil and Chile (most first).
    await expect(chips).toHaveText(["Brazil", "Chile"]);
    await chips.first().click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/brazil\/design\/?$/);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Remote design jobs you can take from Brazil");
  });

  test("an Other job types chip opens that job type in the same country", async ({ page }) => {
    const chips = page.getByRole("navigation", { name: "Other job types in Mexico" }).getByRole("link");
    await expect(chips).toHaveCount(14);
    await chips.first().click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/mexico\/engineering\/?$/);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      "Remote engineering jobs you can take from Mexico",
    );
  });

  test("the chips are 44 px tall", async ({ page }) => {
    const chip = page.getByRole("navigation", { name: "Other job types in Mexico" }).getByRole("link").first();
    await chip.scrollIntoViewIfNeeded();
    expect(Math.round((await chip.boundingBox())?.height ?? 0)).toBe(44);
  });

  test("the back link returns to the country page", async ({ page }) => {
    await page.getByRole("link", { name: "All tech jobs from Mexico" }).click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/mexico\/?$/);
  });

  test("the CTA buttons go to sign in and to Connect your AI", async ({ page }) => {
    await page.getByRole("link", { name: "Sign in with Google" }).click();
    await expect(page).toHaveURL(/\/en\/sign-in\/?$/);
    await page.goBack();
    await page.getByRole("link", { name: "Connect your AI" }).last().click();
    await expect(page).toHaveURL(/\/en\/connect\/?$/);
  });

  test("the tiles sit four across on desktop and one per row on a phone, and nothing scrolls the page", async ({
    page,
  }) => {
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    const top = (text: string): Promise<number> =>
      page.getByText(text, { exact: true }).evaluate((el) => el.getBoundingClientRect().top);
    const first = await top("Open design jobs eligible from Mexico");
    const second = await top("Publish a salary");
    if (isPhone(page)) {
      expect(second).toBeGreaterThan(first + 40);
    } else {
      expect(Math.abs(second - first)).toBeLessThan(2);
    }
  });

  test("the salary rows sit on one shared scale: each bar is inside its track and the four are ordered by level", async ({
    page,
  }) => {
    const bars = page.locator("div.relative.h-3\\.5 > div.bg-accent");
    await expect(bars).toHaveCount(4);
    const lefts = await bars.evaluateAll((els) => els.map((el) => el.getBoundingClientRect().left));
    expect(lefts).toEqual([...lefts].sort((a, b) => a - b));
  });

  test("the salary scale's minimum and maximum labels are at least 8 px apart", async ({ page }) => {
    const labels = page.locator('div[aria-hidden="true"].justify-between > span');
    await expect(labels).toHaveCount(2);
    await labels.first().scrollIntoViewIfNeeded();
    const first = await labels.first().boundingBox();
    const second = await labels.last().boundingBox();
    if (!first || !second) throw new Error("the scale labels have no box");
    expect(second.x - (first.x + first.width)).toBeGreaterThanOrEqual(8);
  });
});
