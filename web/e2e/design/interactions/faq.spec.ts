import { expect, test } from "@playwright/test";

// FAQ and How it works have no design file (FR-011). Their interactions are the native ones: a question opens and
// closes, and the onward links and buttons navigate.
test.describe("faq", () => {
  test("a question opens its answer and a second click closes it", async ({ page }) => {
    await page.goto("/en/faq");
    const first = page.locator("details").first();
    await expect(first).not.toHaveAttribute("open", "");
    await first.locator("summary").click();
    await expect(first).toHaveAttribute("open", "");
    await expect(first.locator("p")).toBeVisible();
    await first.locator("summary").click();
    await expect(first).not.toHaveAttribute("open", "");
  });

  test("the questions draw no native marker (the designs hide it) and still open from the keyboard", async ({
    page,
  }) => {
    await page.goto("/en/faq");
    const first = page.locator("details").first();
    const summary = first.locator("summary");
    expect(await summary.evaluate((el) => getComputedStyle(el).listStyleType)).toBe("none");
    await summary.focus();
    await page.keyboard.press("Enter");
    await expect(first).toHaveAttribute("open", "");
    await page.keyboard.press("Space");
    await expect(first).not.toHaveAttribute("open", "");
  });

  test("how it works: the onward links and the two buttons navigate", async ({ page }) => {
    await page.goto("/en/how-it-works");
    await page.getByRole("link", { name: "Questions and answers" }).click();
    await expect(page).toHaveURL(/\/en\/faq\/?$/);
    await page.goto("/en/how-it-works");
    await page.getByRole("link", { name: "Connect your AI assistant" }).click();
    await expect(page).toHaveURL(/\/en\/connect\/?$/);
  });
});
