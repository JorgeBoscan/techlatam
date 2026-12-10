// Connect page + token lifecycle e2e (T092): create a token, see the
// value and the filled-in setup steps, confirm, reload, see the list
// without the value, open the placeholder setup steps, revoke with
// confirmation — at both viewports.
//
// Self-contained by design, like WP07's `public-shell.spec.ts` and
// WP12's `signin-shell.spec.ts`: no import from `web/e2e/routes.ts` or
// `web/e2e/helpers/`, which are WP02's owned_files on lane-b and
// unreachable from this lane until consolidation. `make e2e` has no
// `playwright.config.*` in this lane either (same precedent) — this spec
// is written for consolidation to pick up, not run standalone here.
//
// The app runs against the in-memory mock API (`NEXT_PUBLIC_API_MOCK=1`
// at build time — see `src/lib/api-client.ts`), so `GET /v1/me` always
// resolves to a signed-in user session without a real identity provider;
// no sign-in step is needed before visiting `(app)` routes.
import { expect, test } from "@playwright/test";

const LOCALES = ["en", "es", "pt"] as const;
const VIEWPORTS: readonly { readonly width: number; readonly height: number; readonly label: string }[] = [
  { width: 360, height: 640, label: "360x640" },
  { width: 390, height: 844, label: "390x844" },
];

function connectUrl(locale: string): string {
  return `/${locale}/connect`;
}

for (const locale of LOCALES) {
  test.describe(`connect + tokens (${locale})`, () => {
    for (const viewport of VIEWPORTS) {
      test(`${viewport.label}: no horizontal page scroll`, async ({ page }) => {
        await page.setViewportSize(viewport);
        await page.goto(connectUrl(locale));
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();

        const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
        const clientWidth = await page.evaluate(() => document.documentElement.clientWidth);
        expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
      });
    }

    test("full journey: create, see the value once, confirm, reload, revoke", async ({ page }) => {
      await page.goto(connectUrl(locale));

      // The tools table lists the server's tools (T087, v0-33).
      await expect(page.getByText("set_profile")).toBeVisible();
      await expect(page.getByText("get_profile")).toBeVisible();
      await expect(page.getByText("list_new_jobs")).toBeVisible();
      await expect(page.getByText("get_job")).toBeVisible();
      await expect(page.getByText("update_job_status")).toBeVisible();

      // Create a token.
      await page.getByTestId("token-create-trigger").click();
      const name = `e2e ${Date.now().toString()}`;
      await page.getByTestId("token-name").fill(name);
      await page.getByTestId("token-submit").click();

      // Shown once, with the filled-in setup steps already carrying it.
      const value = page.getByTestId("token-value");
      await expect(value).toBeVisible();
      const token = (await value.textContent()) ?? "";
      expect(token.length).toBeGreaterThan(0);
      await expect(page.getByTestId("setup-code-claudeDesktop")).toContainText(token);

      // The design's "Copy your token" dialog has one way out: an outside
      // click and Escape both leave it open.
      await page.mouse.click(5, 5);
      await page.keyboard.press("Escape");
      await expect(value).toBeVisible();

      await page.getByTestId("token-confirm").click();
      await expect(value).toHaveCount(0);

      // After a reload, the value is unrecoverable; the list shows the
      // name, not the value.
      await page.reload();
      await expect(page.getByText(name)).toBeVisible();
      await expect(page.getByText(token)).toHaveCount(0);

      // The placeholder setup steps are reachable independently of the
      // token just created.
      await page.getByTestId("setup-steps-trigger").click();
      // The dialog opens on "Sign in" (FR-016); the placeholder lives under "Use a token".
      await page.getByTestId("setup-mode-token-claudeDesktop").click();
      await expect(page.getByTestId("setup-code-claudeDesktop")).toContainText("YOUR_TOKEN");
      await page.keyboard.press("Escape");

      // Revoke, with confirmation, and the row disappears without a reload.
      // Locale-proof: the revoke/confirm accessible names are translated
      // (es "Revocar …", pt "Revogar …"), so this locates by the testid
      // prefixes `token-revoke-${id}` / `token-revoke-confirm-${id}`
      // instead (web/src/components/app/tokens/revoke-dialog.tsx), never
      // by matching user-visible English prose.
      const row = page.locator(`tr:has-text("${name}")`);
      await row.locator('[data-testid^="token-revoke-"]').click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toContainText(name);
      await dialog.locator('[data-testid^="token-revoke-confirm-"]').click();
      await expect(page.getByText(name)).toHaveCount(0);
    });
  });
}
