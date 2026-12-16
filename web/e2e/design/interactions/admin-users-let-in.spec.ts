import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/AdminUsers.dc.html with Let in (v1-18): the accent button on a waitlisted row, the
// confirm dialog, and the row after. The admin session is the stand-in's "admin" seed.
const WAITING = "diego.martinez@example.test";

async function open(page: Page): Promise<void> {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, "tl.e2eRole");
  await page.goto("/en/admin/users");
  await expect(page.getByRole("table", { name: "Users" })).toBeVisible();
}

test.describe("admin users let in", () => {
  test("a waitlisted row has Let in in place of Actions; other rows keep Actions", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("button", { name: `Let in ${WAITING}` })).toBeVisible();
    await expect(page.getByRole("button", { name: `Actions for ${WAITING}` })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Let in valentina.rojas@example.test" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Actions for valentina.rojas@example.test" })).toBeVisible();
  });

  test("Let in opens the dialog; Cancel closes it and the row stays waitlisted", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: `Let in ${WAITING}` }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByText(`Let ${WAITING} in?`)).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByRole("button", { name: `Let in ${WAITING}` })).toBeVisible();
  });

  test("Escape closes the dialog without letting anyone in", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: `Let in ${WAITING}` }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(page.getByRole("button", { name: `Let in ${WAITING}` })).toBeVisible();
  });

  test("confirming with a note makes the row Active with Actions and the Waitlist count drops by one", async ({
    page,
  }) => {
    await open(page);
    await expect(page.getByRole("button", { name: /^Waitlist \(3\)$/ })).toBeVisible();
    await page.getByRole("button", { name: `Let in ${WAITING}` }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Note (optional)").fill("Invited");
    await dialog.getByRole("button", { name: "Let in", exact: true }).click();
    await expect(page.getByText(`${WAITING} can now sign in.`)).toBeVisible();
    await expect(page.getByRole("button", { name: /^Waitlist \(2\)$/ })).toBeVisible();
    await expect(page.getByRole("button", { name: `Actions for ${WAITING}` })).toBeVisible();
    await expect(page.getByRole("button", { name: `Let in ${WAITING}` })).toHaveCount(0);
  });
});
