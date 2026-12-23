import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/AdminUsers.dc.html with Open profile (v1-61): the render's button in the User
// actions card, the reason dialog and the read-only profile card. The admin session is the stand-in's "admin" seed.
const WITH_PROFILE = "valentina.rojas@example.test";
const OPEN = "Open profile (reason required)";

async function open(page: Page): Promise<void> {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, "tl.e2eRole");
  await page.goto("/en/admin/users");
  await expect(page.getByRole("table", { name: "Users" })).toBeVisible();
  await page.getByRole("button", { name: `Actions for ${WITH_PROFILE}` }).click();
}

test.describe("admin-users-profile open profile", () => {
  test("the button is in the User actions card, after Grant and before Reset", async ({ page }) => {
    await open(page);
    const card = page.getByRole("region", { name: "User actions" });
    await expect(card.getByRole("button")).toHaveText(["Ban", "Grant AI access", OPEN, "Reset account"]);
  });

  test("a blank reason shows the error and the dialog stays; Escape closes it and shows no profile", async ({
    page,
  }) => {
    await open(page);
    await page.getByRole("button", { name: OPEN }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: "Open profile", exact: true }).click();
    await expect(dialog.getByText("Enter a reason")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(page.getByRole("region", { name: /^Profile:/ })).toHaveCount(0);
    await expect(page.getByRole("button", { name: OPEN })).toBeFocused();
  });

  test("confirming with a reason shows the card; Close profile removes it and returns focus to the button", async ({
    page,
  }) => {
    await open(page);
    await page.getByRole("button", { name: OPEN }).click();
    await page.getByRole("dialog").getByRole("textbox").fill("Support email");
    await page.getByRole("dialog").getByRole("button", { name: "Open profile", exact: true }).click();
    const card = page.getByRole("region", { name: `Profile: ${WITH_PROFILE}` });
    await expect(card.getByText("Backend engineer, Platform engineer")).toBeVisible();
    await expect(card.getByText("Opened for support. This view is recorded in the audit log.")).toBeVisible();
    await card.getByRole("button", { name: "Close profile" }).click();
    await expect(card).toHaveCount(0);
    await expect(page.getByRole("button", { name: OPEN })).toBeFocused();
  });
});
