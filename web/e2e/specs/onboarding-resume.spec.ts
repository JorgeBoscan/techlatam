// Resuming an unfinished onboarding and the two paths. A user who saved a profile but no preferences signs in and
// lands on step 2, opening /onboarding resumes there too, and step 1 stays reachable through the back link to edit it.
// The indicator and the back links come from server state and the URL, so a reload shows the same step on both paths:
// three steps for the short form, two for paste and connect (FR-011).
//
// Self-contained like onboarding.spec.ts: the blank account is the stand-in's "admin" seed (role key below), and
// `tl.mockProfileSaved.admin` (api-mock/store.ts, MOCK_PROFILE_SAVED_KEY) starts it with a profile saved, since the
// stand-in keeps the profile only in page memory and signing in reloads the page. `tl.e2eSetProfile` gives the account
// a complete profile from "the assistant" (source mcp), the two-step account.
import { expect, type Page, test } from "@playwright/test";

import { signInWithMockGoogle } from "../helpers/sign-in";

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";
const MOCK_PROFILE_SAVED_KEY = "tl.mockProfileSaved.admin";
const E2E_SET_PROFILE_KEY = "tl.e2eSetProfile";

const VIEWPORTS = [
  { width: 390, height: 844, label: "390x844" },
  { width: 1440, height: 900, label: "1440x900" },
] as const;

async function startAs(page: Page, seed: "profileSaved" | "connected" | "blank"): Promise<void> {
  await page.addInitScript(
    ([roleKey, savedKey, setProfileKey, which]: readonly [string, string, string, string]) => {
      window.localStorage.setItem(roleKey, "admin");
      if (which === "profileSaved") window.sessionStorage.setItem(savedKey, "1");
      if (which === "connected") window.localStorage.setItem(setProfileKey, "1");
    },
    [E2E_ROLE_STORAGE_KEY, MOCK_PROFILE_SAVED_KEY, E2E_SET_PROFILE_KEY, seed] as const,
  );
}

async function expectNoHorizontalScroll(page: Page): Promise<void> {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

async function expectIndicator(page: Page, text: string, segments: number): Promise<void> {
  await expect(page.getByTestId("onboarding-progress-text")).toHaveText(text);
  await expect(page.locator("[data-testid^='onboarding-step-']")).toHaveCount(segments);
}

for (const viewport of VIEWPORTS) {
  test(`${viewport.label}: profile saved, no preferences: sign-in lands on step 2, and step 1 is still reachable`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await startAs(page, "profileSaved");

    await page.goto("/en/sign-in");
    await signInWithMockGoogle(page);
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);
    await expect(page.getByTestId("preferences-back")).toBeVisible();

    // The back link edits step 1 instead of being sent forward again.
    await page.getByTestId("preferences-back").click();
    await expect(page).toHaveURL(/\/en\/onboarding\?edit=1$/);

    // Opening onboarding afresh resumes at step 2.
    await page.goto("/en/onboarding");
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);

    await expectNoHorizontalScroll(page);
  });

  test(`${viewport.label}: the short form path reads Step n of 3 on every step, and a reload keeps it`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await startAs(page, "profileSaved");

    // Step 1 (editing), then step 2, then the list asked for early: it resumes at the first incomplete step.
    await page.goto("/en/onboarding?edit=1");
    await expectIndicator(page, "Step 1 of 3", 3);
    await page.reload();
    await expectIndicator(page, "Step 1 of 3", 3);

    await page.goto("/en/onboarding/preferences");
    await expectIndicator(page, "Step 2 of 3", 3);
    await page.reload();
    await expectIndicator(page, "Step 2 of 3", 3);

    await page.goto("/en/onboarding/list");
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);
    await expectNoHorizontalScroll(page);
  });

  test(`${viewport.label}: step 1 reads Step 1 of 2 for paste and connect, Step 1 of 3 otherwise, after a reload too`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await startAs(page, "blank");

    for (const [search, text, count] of [
      ["", "Step 1 of 3", 3],
      ["?method=form", "Step 1 of 3", 3],
      ["?method=paste", "Step 1 of 2", 2],
      ["?method=connect", "Step 1 of 2", 2],
    ] as const) {
      await page.goto(`/en/onboarding${search}`);
      await expectIndicator(page, text, count);
      await page.reload();
      await expectIndicator(page, text, count);
    }
    await expectNoHorizontalScroll(page);
  });

  test(`${viewport.label}: the connect path is two steps: the list reads Step 2 of 2, Back returns to step 1 with the method chosen, and nothing bounces`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await startAs(page, "connected");

    // A complete two-step account opening step 1 afresh resumes at the list.
    await page.goto("/en/onboarding");
    await expect(page).toHaveURL(/\/en\/onboarding\/list$/);
    await expectIndicator(page, "Step 2 of 2", 2);
    await page.reload();
    await expect(page).toHaveURL(/\/en\/onboarding\/list$/);
    await expectIndicator(page, "Step 2 of 2", 2);

    const back = page.getByTestId("onboarding-list-back");
    await expect(back).toHaveAttribute("href", "/en/onboarding?edit=1&method=connect");
    await back.click();
    await expect(page).toHaveURL(/\/en\/onboarding\?edit=1&method=connect$/);
    await expectIndicator(page, "Step 1 of 2", 2);
    await page.reload();
    await expect(page).toHaveURL(/\/en\/onboarding\?edit=1&method=connect$/);
    await expectIndicator(page, "Step 1 of 2", 2);
    await expectNoHorizontalScroll(page);
  });
}
