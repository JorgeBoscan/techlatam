// The Apply kit and "Report this job" (F13, F14) on the job detail, against the in-memory stand-in API.
// Fixture job 9 carries application questions and fixture job 10 none (api-mock/reports.ts); neither has a status yet,
// so both are in Today's "New" tab. The design rows (e2e/design/rows/report-dialog.ts, job-detail.ts) take the screenshots.
import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

const WITH_QUESTIONS = "00000000-0000-4000-8000-000000000009";
const WITHOUT_QUESTIONS = "00000000-0000-4000-8000-000000000010";

/** Touch targets are a phone rule (web/AGENTS.md); the desktop rows follow the render's 36 px. */
async function expectPhoneTouchTargets(page: Page): Promise<void> {
  if ((page.viewportSize()?.width ?? 0) <= 640) await expectTouchTargets(page);
}

/** On a phone the kit sits in the "Apply kit" accordion, closed to begin with. */
async function openKit(page: Page): Promise<void> {
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible(); // the layout is known once the title is drawn
  const summary = page.locator("summary", { hasText: "Apply kit" });
  if (await summary.isVisible()) await summary.click();
}

test("the job detail shows the kit's lists, numbered questions and the tailor link", async ({ page }) => {
  await page.goto(`/en/jobs?id=${WITH_QUESTIONS}`);
  await openKit(page);
  await expect(page.getByText("You meet", { exact: true })).toBeVisible();
  await expect(page.getByText("Missing or to confirm", { exact: true })).toBeVisible();
  await expect(page.getByText("Application questions (from the source)")).toBeVisible();
  await expect(page.getByText("1. Why are you interested in this role?")).toBeVisible();
  await expect(page.getByRole("link", { name: "Open official posting" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Mark as applied" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Tailor my CV for this job" })).toHaveAttribute(
    "href",
    `/en/tailor?id=${WITH_QUESTIONS}`,
  );
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);
  await expectPhoneTouchTargets(page);
});

test("a job without questions hides that list", async ({ page }) => {
  await page.goto(`/en/jobs?id=${WITHOUT_QUESTIONS}`);
  await openKit(page);
  await expect(page.getByText("You meet", { exact: true })).toBeVisible();
  await expect(page.getByText("Application questions (from the source)")).toHaveCount(0);
});

test("reporting a job as closed sends the person to Today and the job is gone from the list", async ({ page }) => {
  await page.goto(`/en/jobs?id=${WITH_QUESTIONS}`);
  const title = (await page.getByRole("heading", { level: 1 }).innerText()).trim();
  await page.goto("/en/today");
  await expect(page.getByRole("article").filter({ hasText: title })).toHaveCount(1); // positive control

  await page.goto(`/en/jobs?id=${WITH_QUESTIONS}`);
  await page.getByRole("button", { name: "Report this job" }).click();
  const dialog = page.getByRole("dialog", { name: "Report this job" });
  await expect(dialog.getByRole("button", { name: "Send report" })).toBeDisabled();
  await expectPhoneTouchTargets(page);
  await expectNoAccessibilityViolations(page);
  await dialog.getByRole("radio", { name: "The job is closed" }).check();
  await dialog.getByRole("button", { name: "Send report" }).click();

  await expect(page).toHaveURL(/\/en\/today/);
  await expect(page.getByRole("article")).not.toHaveCount(0);
  await expect(page.getByRole("article").filter({ hasText: title })).toHaveCount(0);
});

test("a report that doesn't hide the job closes the dialog and the page shows it as reported, even after a reload", async ({
  page,
}) => {
  await page.goto(`/en/jobs?id=${WITHOUT_QUESTIONS}`);
  await page.getByRole("button", { name: "Report this job" }).click();
  const dialog = page.getByRole("dialog", { name: "Report this job" });
  await dialog.getByRole("radio", { name: "Wrong salary" }).check();
  await expect(dialog.getByRole("textbox")).toHaveCount(0); // reasons only: no free text
  await dialog.getByRole("button", { name: "Send report" }).click();
  await expect(page.getByRole("status").filter({ hasText: "You reported this job on" })).toBeVisible();
  await expect(dialog).toHaveCount(0);
  await expect(page).toHaveURL(/\/en\/jobs\?id=/);
  await expect(page.getByRole("button", { name: "Report this job" })).toBeDisabled();

  await page.reload(); // one report per person per job: the job page still knows
  await expect(page.getByRole("status").filter({ hasText: "You reported this job on" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Report this job" })).toBeDisabled();
});
