// Resuming an unfinished onboarding: a user who saved a profile but no preferences signs in and lands on step 2,
// opening /onboarding resumes there too, and step 1 stays reachable through the back link to edit it.
//
// Self-contained like onboarding.spec.ts: the blank account is the stand-in's "admin" seed (role key below), and
// `tl.mockProfileSaved.admin` (api-mock/store.ts, MOCK_PROFILE_SAVED_KEY) starts it with a profile saved, since the
// stand-in keeps the profile only in page memory and signing in reloads the page.
import { expect, test } from "@playwright/test";

import { signInWithMockGoogle } from "../helpers/sign-in";

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";
const MOCK_PROFILE_SAVED_KEY = "tl.mockProfileSaved.admin";

const VIEWPORTS = [
  { width: 390, height: 844, label: "390x844" },
  { width: 1440, height: 900, label: "1440x900" },
] as const;

for (const viewport of VIEWPORTS) {
  test(`${viewport.label}: profile saved, no preferences: sign-in lands on step 2, and step 1 is still reachable`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await page.addInitScript(
      ([roleKey, seedKey]: readonly [string, string]) => {
        window.localStorage.setItem(roleKey, "admin");
        window.sessionStorage.setItem(seedKey, "1");
      },
      [E2E_ROLE_STORAGE_KEY, MOCK_PROFILE_SAVED_KEY] as const,
    );

    await page.goto("/en/sign-in");
    await signInWithMockGoogle(page);
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);
    await expect(page.getByTestId("preferences-back")).toBeVisible();

    // The back link edits step 1 instead of being sent forward again.
    await page.getByTestId("preferences-back").click();
    await expect(page).toHaveURL(/\/en\/onboarding\?edit=1$/);
    await expect(page.getByTestId("profile-skip")).toBeVisible();

    // Opening onboarding afresh resumes at step 2.
    await page.goto("/en/onboarding");
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
  });
}
