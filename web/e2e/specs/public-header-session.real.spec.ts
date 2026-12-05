// The public header follows the sign-in state (maintainer, 2026-12-05), in the REAL-mode build (the mock build has no
// stored session). Signed in is this tab holding the refresh token sign-in stores, which is all the header reads; it is
// seeded here, and nothing leaves the machine (the sign-in and API hosts are `.test` names, refused below).
import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { skipWhen } from "../design/lib/skip";

const BASE_URL = `http://127.0.0.1:${process.env["E2E_REAL_PORT"] ?? "0"}`;
const REFRESH_KEY = "techlatam.refresh_token";
/** Set to keep the screenshots of both states (the coordinator's check); unset, none are written. */
const SHOT_DIR = process.env["HEADER_SHOT_DIR"];

test.use({ baseURL: BASE_URL });

const PAGES = [
  { name: "landing", path: "/en" },
  { name: "sources", path: "/en/sources" },
] as const;

async function open(page: Page, path: string, signedIn: boolean): Promise<void> {
  await page.route(/\.test\//, (route) => route.abort());
  if (signedIn) {
    await page.addInitScript((key) => {
      window.sessionStorage.setItem(key, "e2e-refresh-token");
    }, REFRESH_KEY);
  }
  await page.goto(path);
}

const bar = (page: Page) => page.getByRole("banner");

for (const { name, path } of PAGES) {
  test(`${name}: Sign in when signed out, Today when signed in, in the same slot`, async ({ page }, testInfo) => {
    const width = page.viewportSize()?.width ?? 0;
    await open(page, path, false);
    const signIn = bar(page).getByRole("link", { name: "Sign in", exact: true });
    await expect(signIn).toBeVisible();
    await expect(signIn).toHaveAttribute("href", "/en/sign-in");
    await expect(bar(page).getByRole("link", { name: "Today", exact: true })).toHaveCount(0);
    const outBox = await signIn.boundingBox();
    if (SHOT_DIR) await page.screenshot({ path: `${SHOT_DIR}/${name}-signed-out-${String(width)}.png` });

    await open(page, path, true);
    const today = bar(page).getByRole("link", { name: "Today", exact: true });
    await expect(today).toBeVisible();
    await expect(today).toHaveAttribute("href", "/en/today");
    await expect(bar(page).getByRole("link", { name: "Sign in", exact: true })).toHaveCount(0);
    // No layout shift: the control keeps the signed-out one's place and size.
    const inBox = await today.boundingBox();
    expect(inBox).not.toBeNull();
    expect(outBox).not.toBeNull();
    const place = (box: typeof inBox): string =>
      [box?.x, box?.y, box?.width, box?.height].map((v) => Math.round(v ?? -1)).join(",");
    expect(place(inBox)).toBe(place(outBox));
    if (SHOT_DIR) await page.screenshot({ path: `${SHOT_DIR}/${name}-signed-in-${String(width)}.png` });
    testInfo.annotations.push({ type: "viewport", description: String(width) });
  });
}

test("sources, phone menu: Today replaces Sign in when signed in", async ({ page }, testInfo) => {
  skipWhen(testInfo.project.name !== "phone", "the menu button is the phone bar's");
  await open(page, "/en/sources", true);
  await page.getByRole("button", { name: "Open menu" }).click();
  const drawer = page.getByRole("dialog");
  await expect(drawer.getByRole("link", { name: "Today", exact: true })).toHaveAttribute("href", "/en/today");
  await expect(drawer.getByRole("link", { name: "Sign in", exact: true })).toHaveCount(0);
  if (SHOT_DIR) await page.screenshot({ path: `${SHOT_DIR}/sources-menu-signed-in-390.png` });
});

// The "Continue with Google" calls to action follow the same state: Go to Today, same button, same place.
const CTAS = [
  { name: "hero", path: "/en", scope: "main section", out: "Continue with Google", in: "Go to Today" },
  { name: "how-it-works", path: "/en/how-it-works", scope: "main", out: "Continue with Google", in: "Go to Today" },
] as const;

for (const cta of CTAS) {
  test(`${cta.name}: ${cta.out} when signed out, ${cta.in} when signed in, in the same place`, async ({ page }) => {
    const width = page.viewportSize()?.width ?? 0;
    await open(page, cta.path, false);
    const out = page.locator(cta.scope).first().getByRole("link", { name: cta.out, exact: true });
    await expect(out).toHaveAttribute("href", "/en/sign-in");
    const outBox = await out.boundingBox();
    await open(page, cta.path, true);
    const into = page.locator(cta.scope).first().getByRole("link", { name: cta.in, exact: true });
    await expect(into).toHaveAttribute("href", "/en/today");
    await expect(page.getByRole("link", { name: cta.out, exact: true })).toHaveCount(0);
    const inBox = await into.boundingBox();
    const place = (box: typeof inBox): string =>
      [box?.x, box?.y, box?.width, box?.height].map((v) => Math.round(v ?? -1)).join(",");
    expect(place(inBox)).toBe(place(outBox));
    if (SHOT_DIR) {
      await into.scrollIntoViewIfNeeded();
      await page.screenshot({ path: `${SHOT_DIR}/${cta.name}-signed-in-${String(width)}.png` });
    }
  });
}
