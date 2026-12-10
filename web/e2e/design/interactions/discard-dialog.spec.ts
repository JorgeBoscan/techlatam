import { expect, test } from "@playwright/test";

import { JOB_ROUTE } from "../rows/job-detail";

// Interactions of docs/design/pages/DiscardDialog.dc.html, opened from the job's Status control.
test.beforeEach(async ({ page }) => {
  await page.goto(JOB_ROUTE);
  await page.getByRole("combobox", { name: "Status" }).selectOption("discarded");
  await expect(page.getByRole("dialog", { name: "Discard this job" })).toBeVisible();
});

test("opens as a 480 px card on desktop and full screen on a phone", async ({ page }) => {
  const box = await page.getByRole("dialog").boundingBox();
  const viewport = page.viewportSize();
  if (!box || !viewport) throw new Error("no dialog box");
  if (viewport.width <= 640) {
    expect(box).toMatchObject({ x: 0, y: 0, width: viewport.width });
    expect(box.height).toBeGreaterThanOrEqual(viewport.height - 1);
  } else {
    expect(box.width).toBeCloseTo(480, 0);
  }
});

test("Cancel closes it, leaves the status alone and returns focus to the Status select", async ({ page }) => {
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByRole("combobox", { name: "Status" })).toBeFocused();
  await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("new");
});

test("the Close button closes it, leaves the status alone and returns focus to the Status select", async ({ page }) => {
  await page.getByRole("button", { name: "Close" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByRole("combobox", { name: "Status" })).toBeFocused();
  await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("new");
});

test("Escape closes it and returns focus to the Status select", async ({ page }) => {
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByRole("combobox", { name: "Status" })).toBeFocused();
});

test("Discard confirms: the dialog closes, the job is discarded and focus returns to the Status select", async ({
  page,
}) => {
  await page.getByRole("radio", { name: "Salary too low" }).check();
  await page.getByRole("button", { name: "Discard", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  const status = page.getByRole("combobox", { name: "Status" });
  await expect(status).toHaveValue("discarded");
  // The request is in flight while focus returns, so the select must stay focusable then (not `disabled`).
  await expect(status).toBeFocused();
  // And it stays there once the request settles (the select is aria-disabled until then).
  await expect(status).not.toHaveAttribute("aria-disabled", "true");
  await expect(status).toBeFocused();
});

test("Discard with no reason keeps the dialog and the job, shows 'Choose a reason' and focuses the first radio (v0-33)", async ({
  page,
}) => {
  await page.getByRole("button", { name: "Discard", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  const error = page.getByText("Choose a reason");
  await expect(error).toBeVisible();
  await expect(page.getByRole("group", { name: "Reason" })).toHaveAttribute("aria-invalid", "true");
  await expect(page.getByRole("radio", { name: "Salary too low" })).toBeFocused();

  // Choosing a reason clears the error, and Discard now goes through.
  await page.getByRole("radio", { name: "Not my role" }).check();
  await expect(error).toBeHidden();
  await page.getByRole("button", { name: "Discard", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("discarded");
});
