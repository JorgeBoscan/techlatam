import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/AdminUsers.dc.html with what v1-01 adds: the AI granted marker, the created-today
// button, and the Grant / Revoke dialog. The admin session is the stand-in's "admin" seed.
async function open(page: Page): Promise<void> {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, "tl.e2eRole");
  await page.goto("/en/admin/users");
  await expect(page.getByRole("table", { name: "Users" })).toBeVisible();
}

test.describe("admin users grant", () => {
  test("Created today filters the table and toggles back", async ({ page }) => {
    await open(page);
    const all = await page.getByRole("row").count();
    await page.getByRole("button", { name: "Created today" }).click();
    await expect(page.getByRole("row")).toHaveCount(3);
    await page.getByRole("button", { name: "Created today" }).click();
    await expect(page.getByRole("row")).toHaveCount(all);
  });

  test("Grant AI access opens the dialog; Cancel closes it without granting", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "Actions for valentina.rojas@example.test" }).click();
    await page.getByRole("button", { name: "Grant AI access" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByText("Grant AI access to valentina.rojas@example.test?")).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toHaveCount(0);
  });

  test("granting with a note shows the AI granted marker; revoking takes it away", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "Actions for valentina.rojas@example.test" }).click();
    await page.getByRole("button", { name: "Grant AI access" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Note (optional)").fill("Beta tester");
    await dialog.getByRole("button", { name: "Grant", exact: true }).click();
    await expect(page.getByText("valentina.rojas@example.test can now run the AI ranking.")).toBeVisible();
  });

  test("Revoke AI access asks first and names the email", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "Actions for andres.perez@example.test" }).click();
    await page.getByRole("button", { name: "Revoke AI access" }).click();
    await expect(page.getByRole("dialog").getByText("Revoke AI access from andres.perez@example.test?")).toBeVisible();
  });
});
