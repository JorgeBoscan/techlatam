// A brand-new account's Profile page: nothing stored yet, so the API answers `404` for both the profile and the
// preferences. The page must still show the sources card and an empty form, never only its title. Runs on both
// projects (phone 390, desktop 1440). The "admin" mock seed is the blank account, picked before the first load the
// same way onboarding.spec.ts does it.
import { expect, test } from "@playwright/test";

import { expectNoHorizontalPageScroll } from "../helpers";

/** Mirrors `api-mock/role.ts`'s `E2E_ROLE_STORAGE_KEY`. */
const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

test("a new user's Profile shows onboarding's method tabs and an empty form", async ({ page }) => {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, E2E_ROLE_STORAGE_KEY);
  await page.goto("/en/profile");

  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Profile" })).toBeVisible();
  await expect(main.getByRole("button", { name: "Save profile" })).toBeVisible();
  for (const name of ["Short form", "Paste a profile", "Connect your AI", "Upload CV"]) {
    await expect(main.getByRole("radio", { name })).toBeAttached();
  }
  await expect(main.getByTestId("profile-status")).toContainText("Nothing saved yet");
  await expect(main.getByRole("alert")).toHaveCount(0);
  await expectNoHorizontalPageScroll(page);
});
