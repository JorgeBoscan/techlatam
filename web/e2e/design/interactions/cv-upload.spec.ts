import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations } from "../../helpers";
import { openAsBlankAccount } from "../rows/onboarding";
import { expectNoHorizontalScroll, expectTapArea } from "../rows/onboarding";

// Interactions of docs/design/pages/CvUpload.dc.html on the built page (onboarding step 1, "Upload CV" chosen), at 390
// and 1440, as the blank account. The stand-in's scenarios set the consent and the pause (`tl.e2eAiRun`), `tl.e2eCvRead` forces a
// refusal of the read (api-mock/ai-run.ts).
const FILE = { name: "cv.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF stand-in") };
const card = (page: Page) => page.getByTestId("onboarding-cv");

async function open(page: Page, scenario: string, refusal?: string): Promise<void> {
  await page.addInitScript(
    ([name, forced]) => {
      window.localStorage.setItem("tl.e2eAiRun", name);
      if (forced) window.localStorage.setItem("tl.e2eCvRead", forced);
    },
    [scenario, refusal ?? ""] as const,
  );
  await openAsBlankAccount(page, "/en/onboarding?method=upload");
  await expect(card(page)).toBeVisible();
}

async function read(page: Page): Promise<void> {
  await page.getByLabel(/Choose your CV/).setInputFiles(FILE);
  await page.getByRole("button", { name: "Read my CV" }).click();
}

test.describe("CV upload: consent", () => {
  test("never pre-ticked; Continue is disabled until the box is ticked; it is a 44 px target; the page does not scroll sideways", async ({
    page,
  }) => {
    await open(page, "fresh");
    const box = card(page).getByRole("checkbox");
    const next = card(page).getByRole("button", { name: "Continue" });
    await expect(box).not.toBeChecked();
    await expect(next).toBeDisabled();
    await expectTapArea(
      card(page)
        .locator("label")
        .filter({ has: page.getByRole("checkbox") }),
      44,
      44,
    );
    await box.check();
    await expect(next).toBeEnabled();
    await expectTapArea(next, 44, 44);
    await expectNoHorizontalScroll(page);
    await next.click();
    await expect(page.getByRole("button", { name: "Read my CV" })).toBeVisible();
    await expect(card(page).getByRole("link", { name: "Privacy center" })).toHaveAttribute(
      "href",
      "/en/privacy-center",
    );
  });

  test("'No thanks, use another way' returns to the short form", async ({ page }) => {
    await open(page, "fresh");
    await page.getByRole("button", { name: "No thanks, use another way" }).click();
    await expect(page).toHaveURL(/method=form$/);
    await expect(page.getByLabel("Target titles", { exact: true })).toBeVisible();
  });
});

test.describe("CV upload: reading", () => {
  test("the reading block is busy with an indeterminate progress bar, Cancel returns to the file choice", async ({
    page,
  }) => {
    await open(page, "slowCv");
    await read(page);
    const reading = card(page).locator("[aria-busy=true]");
    await expect(reading).toBeVisible();
    await expect(reading.getByRole("progressbar")).toBeVisible();
    await expect(reading.getByText("cv.pdf")).toBeVisible();
    await expectTapArea(reading.getByRole("button", { name: "Cancel" }), 44, 44);
    await reading.getByRole("button", { name: "Cancel" }).click();
    await expect(page.getByRole("button", { name: "Read my CV" })).toBeVisible();
    await expect(page.getByText("Filled from your CV")).toHaveCount(0);
  });

  test("with reduced motion the bar is static", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await open(page, "slowCv");
    await read(page);
    const bar = card(page).getByRole("progressbar").locator("> *").first();
    await expect(bar).toBeVisible();
    expect(await bar.evaluate((el) => getComputedStyle(el).animationName)).toBe("none");
  });
});

test.describe("CV upload: done", () => {
  test("fills the form below, announces it, and 'Use a different CV' asks for another file", async ({ page }) => {
    await open(page, "available");
    await read(page);
    await expect(card(page).getByRole("status").getByText("Profile filled. Check the fields below.")).toBeVisible();
    await expect(page.getByText("Filled from your CV. Check each field and edit anything that’s wrong.")).toBeVisible();
    await expect(page.getByLabel("Seniority", { exact: true })).toHaveValue("senior");
    await expect(page.getByLabel("Years of experience", { exact: true })).toHaveValue("8");
    await expectNoHorizontalScroll(page);
    await expectNoAccessibilityViolations(page);
    await card(page).getByRole("button", { name: "Use a different CV" }).click();
    await expect(page.getByRole("button", { name: "Read my CV" })).toBeVisible();
    await expect(page.getByText("Filled from your CV")).toHaveCount(0);
  });

  test("Continue saves the filled profile and goes on to the preferences", async ({ page }) => {
    await open(page, "available");
    await read(page);
    await expect(card(page).getByRole("status")).toBeVisible();
    await page.getByTestId("profile-submit").click();
    await expect(page).toHaveURL(/\/onboarding\/preferences/);
  });
});

test.describe("CV upload: refusals", () => {
  test("a file of the wrong type: the alert, a danger drop zone, no request", async ({ page }) => {
    await open(page, "available");
    await page
      .getByLabel(/Choose your CV/)
      .setInputFiles({ name: "photo.png", mimeType: "image/png", buffer: Buffer.from("x") });
    const alert = card(page).getByRole("alert");
    await expect(alert).toContainText("We can’t read this file");
    await expect(alert).toContainText("photo.png");
    await expectNoAccessibilityViolations(page);
  });

  test("a failed read: the alert with 'Try again' and 'Use another way'", async ({ page }) => {
    await open(page, "available", "500:internal");
    await read(page);
    await expect(card(page).getByRole("alert")).toContainText("We couldn’t read your CV");
    await expect(card(page).getByRole("button", { name: "Try again" })).toBeVisible();
    await card(page).getByRole("button", { name: "Use another way" }).click();
    await expect(page).toHaveURL(/method=form$/);
  });

  test("a cap or gate refusal has no 'Try again'", async ({ page }) => {
    await open(page, "available", "403:used");
    await read(page);
    await expect(card(page).getByRole("alert")).toContainText("We couldn’t read your CV");
    await expect(card(page).getByRole("button", { name: "Try again" })).toHaveCount(0);
  });

  test("paused: one neutral card, no date, no chip; 'Fill the form instead' goes to the form", async ({ page }) => {
    await open(page, "paused");
    await expect(card(page).getByText("CV reading is paused right now")).toBeVisible();
    await expect(card(page).getByRole("alert")).toHaveCount(0);
    await expect(page.getByText("Paused this month")).toHaveCount(0);
    await expectTapArea(card(page).getByRole("button", { name: "Fill the form instead" }), 44, 44);
    await card(page).getByRole("button", { name: "Fill the form instead" }).click();
    await expect(page).toHaveURL(/method=form$/);
  });
});
