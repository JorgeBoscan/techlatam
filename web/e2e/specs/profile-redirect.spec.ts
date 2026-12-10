// FR-012: Today and My applications need a complete profile. An account without one is sent to onboarding and never
// sees the list or an error; an account with one sees the page as before. The server's 409 `profile_required` is asked
// for at most once (the unit tests pin that to the client's retry rule; here no API request is repeated).
//
// Accounts, as in onboarding-resume.spec.ts: the "admin" seed has no profile; `tl.mockProfileSaved.admin` gives it a
// profile with no preferences (an old profile without a country); the default "user" seed is complete.
import { expect, type Page, test } from "@playwright/test";

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";
const MOCK_PROFILE_SAVED_KEY = "tl.mockProfileSaved.admin";

const VIEWPORTS = [
  { width: 390, height: 844, label: "390x844" },
  { width: 1440, height: 900, label: "1440x900" },
] as const;

declare global {
  interface Window {
    __sawAlert?: boolean;
  }
}

/** Records whether a `role="alert"` (ListError, ApplicationsError) was ever on the page, not just at the end. */
async function watchForAlerts(page: Page): Promise<void> {
  await page.addInitScript(() => {
    window.__sawAlert = false;
    new MutationObserver(() => {
      if (document.querySelector("[role='alert']")) window.__sawAlert = true;
    }).observe(document, { childList: true, subtree: true });
  });
}

async function startAs(page: Page, account: "none" | "old" | "complete"): Promise<void> {
  await page.addInitScript(
    ([roleKey, savedKey, which]: readonly [string, string, string]) => {
      if (which !== "complete") window.localStorage.setItem(roleKey, "admin");
      if (which === "old") window.sessionStorage.setItem(savedKey, "1");
    },
    [E2E_ROLE_STORAGE_KEY, MOCK_PROFILE_SAVED_KEY, account] as const,
  );
}

for (const viewport of VIEWPORTS) {
  for (const page_ of ["today", "applications"] as const) {
    for (const [account, landing] of [
      ["none", /\/en\/onboarding$/],
      // The step-1 resume rule forwards an old profile whose step-1 fields are all there to step 2.
      ["old", /\/en\/onboarding\/preferences$/],
    ] as const) {
      test(`${viewport.label}: /${page_} with ${account === "none" ? "no profile" : "an old incomplete profile"} lands on onboarding, with no error flash and no loop`, async ({
        page,
      }) => {
        await page.setViewportSize(viewport);
        await watchForAlerts(page);
        await startAs(page, account);
        const apiRequests: string[] = [];
        page.on("request", (request) => {
          if (/\/v1\/(jobs|me\/applications)/.test(request.url())) apiRequests.push(request.url());
        });

        await page.goto(`/en/${page_}`);
        await expect(page).toHaveURL(landing);
        await expect(page.getByTestId("onboarding-progress-text")).toBeVisible();

        // Settled: it stays there (no redirect loop) and never painted an error.
        await page.waitForLoadState("networkidle");
        await expect(page).toHaveURL(landing);
        expect(await page.evaluate(() => window.__sawAlert)).toBe(false);
        // The stand-in answers in the page, so no API request is made at all; with the real API each URL is asked once.
        expect(apiRequests.length).toBeLessThanOrEqual(new Set(apiRequests).size);
      });
    }

    test(`${viewport.label}: /${page_} with a complete profile stays and renders as before`, async ({ page }) => {
      await page.setViewportSize(viewport);
      await startAs(page, "complete");
      await page.goto(`/en/${page_}`);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await page.waitForLoadState("networkidle");
      expect(new URL(page.url()).pathname).toBe(`/en/${page_}`);
    });
  }
}
