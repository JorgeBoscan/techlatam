// The consent page an MCP client's sign-in lands on (FR-005, FR-007, NFR-005) as the static export serves it, at
// phone and desktop size. The stand-in API answers by request id (src/lib/api-mock/fixtures/oauth.ts); approve and
// deny return a same-origin stub address, so the navigation can be asserted without leaving the site.
import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll } from "../helpers";

const ID = {
  normal: "11111111-1111-4111-8111-111111111111",
  loopback: "22222222-2222-4222-8222-222222222222",
  hostile: "33333333-3333-4333-8333-333333333333",
  inactive: "44444444-4444-4444-8444-444444444444",
  failing: "55555555-5555-4555-8555-555555555555",
  hanging: "66666666-6666-4666-8666-666666666666",
} as const;

const open = (page: Page, id: string, locale = "en"): Promise<unknown> => page.goto(`/${locale}/oauth?request=${id}`);

test.describe("the consent page", () => {
  test("shows the app, the destination and the two choices, with no horizontal scroll", async ({ page }) => {
    await open(page, ID.normal);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Allow Claude to use your techlatam account?");
    await expect(page.getByTestId("oauth-redirect-host")).toHaveText("You'll be sent back to claude.ai");
    await expect(page.getByTestId("oauth-loopback")).toHaveCount(0);
    await expect(page.getByTestId("oauth-allow")).toBeVisible();
    await expect(page.getByTestId("oauth-cancel")).toBeVisible();
    await expectNoHorizontalPageScroll(page);
    for (const scheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      await expectNoAccessibilityViolations(page);
    }
  });

  test("a loopback app gets the caution note", async ({ page }) => {
    await open(page, ID.loopback);
    await expect(page.getByTestId("oauth-loopback")).toHaveText("This app runs on your own computer.");
  });

  test("a hostile name stays plain text and the page does not overflow", async ({ page }) => {
    await open(page, ID.hostile);
    const name = page.getByTestId("oauth-client-name");
    await expect(name).toContainText("<script>alert(1)</script>");
    await expect(name.locator("*")).toHaveCount(0);
    await expectNoHorizontalPageScroll(page);
  });

  test("Allow lands on the address the API returned, with code and state", async ({ page }) => {
    await open(page, ID.normal);
    await page.getByTestId("oauth-allow").click();
    await expect(page).toHaveURL(/\/oauth-stub\?code=mock-code&state=mock-state$/);
  });

  test("Cancel lands on the address the API returned for a denial", async ({ page }) => {
    await open(page, ID.normal);
    await page.getByTestId("oauth-cancel").click();
    await expect(page).toHaveURL(/\/oauth-stub\?error=access_denied&state=mock-state$/);
  });

  test("an unknown request and the API's invalid_request redirect say the link is no longer valid", async ({
    page,
  }) => {
    for (const url of ["/en/oauth?request=99999999-9999-4999-8999-999999999999", "/en/oauth?error=invalid_request"]) {
      await page.goto(url);
      await expect(page.getByTestId("oauth-invalid")).toHaveText("Go back to your app and connect again.");
      await expect(page.getByTestId("oauth-allow")).toHaveCount(0);
      await expectNoHorizontalPageScroll(page);
    }
  });

  test("an account that can't connect apps is told so", async ({ page }) => {
    await open(page, ID.inactive);
    await expect(page.getByTestId("oauth-inactive")).toContainText("Only active accounts can connect apps");
    await expect(page.getByTestId("oauth-allow")).toHaveCount(0);
  });

  test("a server error offers a retry", async ({ page }) => {
    await open(page, ID.failing);
    await expect(page.getByTestId("oauth-error")).toBeVisible();
    await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
  });

  test("the copy follows the language", async ({ page }) => {
    await open(page, ID.normal, "es");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      "¿Permitir que Claude use tu cuenta de techlatam?",
    );
    await open(page, ID.normal, "pt");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Permitir que Claude use sua conta do techlatam?");
  });

  test("the API's root hand-off keeps only the request id", async ({ page }) => {
    await page.goto(`/oauth?request=${ID.normal}&junk=1`);
    await expect(page).toHaveURL(
      (url) => /^\/(en|es|pt)\/oauth$/.test(url.pathname) && url.search === `?request=${ID.normal}`,
    );
  });

  // The sign-in redirects keep the query string, so the request id survives (app-shell.tsx, session-provider.tsx).
  test("a signed-out visitor goes to sign-in and back to the same request", async ({ page }) => {
    // The init script runs on every load, so "signing in" below is a marker that stops it signing the visitor out again.
    await page.addInitScript(() => {
      if (window.sessionStorage.getItem("tl.e2eSignedIn") === null) window.localStorage.setItem("tl.e2eSignedOut", "1");
    });
    await open(page, ID.normal);
    // The stand-in retries a 401 three times before the guard acts, so this takes about seven seconds.
    await expect(page).toHaveURL(/\/en\/sign-in\?return=/, { timeout: 20_000 });
    const back = decodeURIComponent(new URL(page.url()).searchParams.get("return") ?? "");
    expect(back).toBe(`/en/oauth?request=${ID.normal}`);
    await page.evaluate(() => {
      window.sessionStorage.setItem("tl.e2eSignedIn", "1");
      window.localStorage.removeItem("tl.e2eSignedOut");
    });
    await page.locator(`a[href="${back}"]`).click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Allow Claude to use your techlatam account?");
  });
});
