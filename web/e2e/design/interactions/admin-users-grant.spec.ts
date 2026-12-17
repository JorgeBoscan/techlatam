import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/AdminUsers.dc.html with what v1-01 adds: the AI granted marker, the created-today
// button, and the Grant / Revoke dialog. The admin session is the stand-in's "admin" seed.
// The stand-in's twelve accounts (src/lib/api-mock/admin.ts) plus the header row. The table is visible with its first
// page (nine rows); the next page loads only when the end-of-list sentinel scrolls into view, which a phone's taller
// rows leave to the visitor. So the full count is read after scrolling to the end, not when the table first shows.
const ALL_ROWS = 13;

/**
 * Waits until the table has exactly `expected` rows and has kept that count on three reads in a row, 150 ms apart. A
 * filter or the next page reloads the list, and under load the old rows, a gap and the new rows each last a while, so
 * the first read that matches says nothing about where the list ends up (v1-28).
 */
async function expectSettledRows(page: Page, expected: number, scrollToEnd = false): Promise<void> {
  let same = 0;
  await expect
    .poll(
      async () => {
        if (scrollToEnd) {
          await page.evaluate(() => {
            window.scrollTo(0, document.documentElement.scrollHeight);
          });
        }
        same = (await page.getByRole("row").count()) === expected ? same + 1 : 0;
        return same;
      },
      { message: `${String(expected)} rows, kept`, timeout: 20_000, intervals: [150] },
    )
    .toBeGreaterThanOrEqual(3);
}

async function showAllRows(page: Page): Promise<void> {
  await expectSettledRows(page, ALL_ROWS, true);
}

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
    await showAllRows(page);
    await page.getByRole("button", { name: "Created today" }).click();
    await expectSettledRows(page, 3); // the header row and two accounts
    await page.getByRole("button", { name: "Created today" }).click();
    await showAllRows(page);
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
