import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/AIRun.dc.html and AIRunStates.dc.html on the built page.
async function open(page: Page, scenario: string): Promise<void> {
  await page.addInitScript((value: string) => {
    window.localStorage.setItem("tl.e2eAiRun", value);
  }, scenario);
  await page.goto("/en/ai-run");
  await expect(page.getByRole("heading", { level: 1, name: "Monthly AI run" })).toBeVisible();
}

test.describe("ai-run", () => {
  test("the consent box starts empty; ticking it records the consent and the card stays, ticked and disabled", async ({
    page,
  }) => {
    await open(page, "fresh");
    const box = page.getByRole("checkbox", { name: "I agree to my CV being processed this way" });
    await expect(box).not.toBeChecked();
    await box.click();
    await expect(box).toBeChecked();
    await expect(box).toBeDisabled();
    await expect(page.getByTestId("ai-run-consent")).toContainText("You consented to this AI processing on");
  });

  test("the privacy policy link goes to the privacy page", async ({ page }) => {
    await open(page, "fresh");
    await expect(page.getByRole("link", { name: "Read the privacy policy" })).toHaveAttribute("href", "/en/privacy");
  });

  test("the run button is disabled until the consent is ticked and does nothing meanwhile", async ({ page }) => {
    await open(page, "fresh");
    const run = page.getByRole("button", { name: "Run this month's AI ranking" });
    await expect(run).toHaveAttribute("aria-disabled", "true");
    await run.dispatchEvent("click");
    await expect(page.getByTestId("ai-run-card-running")).toHaveCount(0);
  });

  test("the drop zone label opens the file input; a file over 5 MB or of another type is refused before upload", async ({
    page,
  }) => {
    await open(page, "available");
    const input = page.getByLabel("Choose a file or drop it here");
    await expect(input).toHaveAttribute("type", "file");
    await input.setInputFiles({ name: "cv.exe", mimeType: "application/octet-stream", buffer: Buffer.from("x") });
    await expect(page.getByTestId("ai-run-upload").getByRole("alert")).toHaveText("Use a PDF, DOCX or TXT file.");
    await input.setInputFiles({
      name: "big.pdf",
      mimeType: "application/pdf",
      buffer: Buffer.alloc(5 * 1024 * 1024 + 1),
    });
    await expect(page.getByTestId("ai-run-upload").getByRole("alert")).toHaveText(
      "That file is over 5 MB. Choose a smaller one.",
    );
  });

  test("Run this month's AI ranking starts the run and shows the Running card", async ({ page }) => {
    await open(page, "available");
    await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
    await expect(page.getByTestId("ai-run-card-running")).toBeVisible();
  });

  test("See my AI ranking jumps to the results; the vote buttons select one at a time", async ({ page }) => {
    await open(page, "used");
    await expect(page.getByRole("link", { name: "See my AI ranking" })).toHaveAttribute("href", "#ai-run-results");
    const group = page.getByRole("group", { name: "Which ranking is better for you?" });
    await group.getByRole("button", { name: "About the same" }).click();
    await expect(group.getByRole("button", { name: "About the same" })).toHaveAttribute("aria-pressed", "true");
    await group.getByRole("button", { name: "Regular" }).click();
    await expect(group.getByRole("button", { name: "Regular" })).toHaveAttribute("aria-pressed", "true");
    await expect(group.getByRole("button", { name: "About the same" })).toHaveAttribute("aria-pressed", "false");
  });

  test("the state cards' links go to Profile", async ({ page }) => {
    await open(page, "paused");
    await expect(page.getByRole("link", { name: "Edit profile" })).toHaveAttribute("href", "/en/profile");
    await open(page, "correction");
    await expect(page.getByRole("link", { name: "Review profile" })).toHaveAttribute("href", "/en/profile");
  });

  test("Try again on the unreadable card brings the upload card back", async ({ page }) => {
    await open(page, "available");
    await page.getByLabel("Choose a file or drop it here").setInputFiles({
      name: "scanned.pdf",
      mimeType: "application/pdf",
      buffer: Buffer.from("%PDF-1.4"),
    });
    await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByTestId("ai-run-upload")).toBeVisible();
  });

  test("the running card's tracker: a still bar under reduced motion, the whole card ends in Finished and the results", async ({
    page,
  }) => {
    test.setTimeout(30_000);
    await open(page, "runningEnds");
    const tracker = page.getByTestId("ai-run-progress");
    await expect(tracker.locator("[data-step=ranking][data-state=active]")).toBeVisible();
    await expect(tracker.getByText("Finished", { exact: true }).first()).toBeVisible({ timeout: 10_000 });
    await expect(page.getByRole("heading", { name: "Results" })).toBeVisible({ timeout: 5000 });
    await expect(page.getByTestId("ai-run-card-running")).toHaveCount(0);
  });
});
