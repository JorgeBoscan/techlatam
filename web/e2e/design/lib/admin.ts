import { expect, type Page } from "@playwright/test";

/** Mirrors `api-mock/role.ts`'s `E2E_ROLE_STORAGE_KEY` and `api-mock/admin.ts`'s `MOCK_ADMIN_VARIANT_KEY`. */
const ROLE_KEY = "tl.e2eRole";
const VARIANT_KEY = "tl.mockAdminMetrics";

export type AdminVariant = "empty" | "no-aws" | "paused" | "error";

/**
 * Opens the Admin overview as the admin session, with the mock answering the given variant (`undefined` is the
 * seeded, loaded one). The role and the variant are read when the page loads, so both are stored first.
 */
export async function openAdmin(page: Page, variant?: AdminVariant): Promise<void> {
  await page.goto("/en/admin");
  await page.evaluate(
    ([roleKey, variantKey, name]) => {
      window.localStorage.setItem(roleKey ?? "", "admin");
      if (name) window.sessionStorage.setItem(variantKey ?? "", name);
      else window.sessionStorage.removeItem(variantKey ?? "");
    },
    [ROLE_KEY, VARIANT_KEY, variant ?? ""],
  );
  await page.reload();
  await page.waitForLoadState("networkidle");
  if (variant === "error") await expect(page.getByText("We couldn't load the overview")).toBeVisible();
  else await expect(page.getByText(/jobs open/)).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}
