import { expect, type Locator, type Page } from "@playwright/test";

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

/**
 * A tile's box height within 2 px of the source's own arithmetic (Admin.dc.html: padding 2 x 24 or 16, border 2, eyebrow
 * lines of 15, value 36, note lines of 20.8, gaps 2 x 6). The eyebrow and value line heights are pinned in
 * `admin-card.tsx`, so a font-metric change shows here.
 */
export async function expectTileHeight(tile: Locator, expected: number): Promise<void> {
  const box = await tile.boundingBox();
  if (!box) throw new Error("no box");
  expect(
    Math.abs(box.height - expected),
    `tile height ${String(box.height)} vs ${String(expected)}`,
  ).toBeLessThanOrEqual(2);
}

/** Mirrors `api-mock/admin-usage.ts`'s `MOCK_ADMIN_USAGE_KEY`. */
const USAGE_KEY = "tl.mockAdminUsage";
const METRICS_KEY = "tl.mockAdminMetrics";

export type UsageVariant = "alerts" | "noAws" | "empty" | "small" | "loading" | "error" | CvVariant;
/** The CV statistics tab's own worlds (`api-mock/cv-statistics.ts`); the Operations tab shows its normal figures for them. */
export type CvVariant = "few" | "applicantsUnderK" | "dominated" | "paired";
export type UsageTab = "Operations" | "Traffic" | "Product" | "CV statistics";
export type UsageRangeDays = 7 | 30 | 90;

/**
 * Opens Admin › Usage as the admin session, the stand-in answering the given state (`undefined` is the seeded one),
 * then picks the tab and the range the way a person does. Loading and error have no ready state to wait for.
 */
export async function openUsage(
  page: Page,
  options: { variant?: UsageVariant; tab?: UsageTab; range?: UsageRangeDays } = {},
): Promise<void> {
  const { variant, tab = "Operations", range = 7 } = options;
  await page.goto("/en/admin/usage");
  await page.evaluate(
    ([roleKey, usageKey, name]) => {
      window.localStorage.setItem(roleKey ?? "", "admin");
      if (name) window.sessionStorage.setItem(usageKey ?? "", name);
      else window.sessionStorage.removeItem(usageKey ?? "");
    },
    [ROLE_KEY, USAGE_KEY, variant ?? ""],
  );
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Usage" })).toBeVisible();
  if (tab !== "Operations") await page.getByRole("tab", { name: tab }).click();
  if (range !== 7) await page.getByRole("button", { name: `${String(range)} days`, exact: true }).click();
  if (variant === "loading") await expect(page.getByRole("status")).toHaveText("Loading figures…");
  else if (variant === "error") await expect(page.getByText("Couldn’t load the figures")).toBeVisible();
  else if (tab === "CV statistics")
    await expect(page.getByText(/people have agreed to CV statistics/).first()).toBeVisible();
  else await expect(page.getByText(/^Generated at /)).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

/** The Overview with its weekly-active figures under k: the stand-in's `hidden-weekly` metrics state. */
export async function openOverviewHiddenWeekly(page: Page): Promise<void> {
  await page.goto("/en/admin");
  await page.evaluate(
    ([roleKey, metricsKey]) => {
      window.localStorage.setItem(roleKey ?? "", "admin");
      window.sessionStorage.setItem(metricsKey ?? "", "hidden-weekly");
    },
    [ROLE_KEY, METRICS_KEY],
  );
  await page.reload();
  await expect(page.getByText(/jobs open/)).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}
