// Signed in, every public page has the app's own header (maintainer, 2026-12-05), in the REAL-mode build (the mock
// build has no stored session). Signed in is this tab holding the refresh token sign-in stores; the page refreshes it
// and reads GET /v1/me. Both hosts are `.test` names answered here, so nothing leaves the machine.
import type { Page, Request } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { skipWhen } from "../design/lib/skip";

const BASE_URL = `http://127.0.0.1:${process.env["E2E_REAL_PORT"] ?? "0"}`;
const API = "https://api.e2e.test";
const COGNITO = "https://auth.example.test";
const REFRESH_KEY = "techlatam.refresh_token";
/** Set to keep the screenshots of both states (the coordinator's check); unset, none are written. */
const SHOT_DIR = process.env["HEADER_SHOT_DIR"];

test.use({ baseURL: BASE_URL });

const ME = {
  id: "00000000-0000-4000-8000-000000000999",
  email: "ana@example.test",
  role: "user",
  status: "active",
  locale: "en",
  theme: "system",
  onboarding: { has_profile: true, has_preferences: true },
};

function cors(request: Request): Record<string, string> {
  return {
    "access-control-allow-origin": request.headers()["origin"] ?? BASE_URL,
    "access-control-allow-headers": "authorization, content-type",
    "access-control-allow-methods": "GET, POST, PATCH, DELETE, OPTIONS",
  };
}

type Visitor = "out" | "in" | "stale";

/** Opens path as a signed-out visitor, a signed-in one, or one whose stored session the API refuses. */
async function open(page: Page, path: string, visitor: Visitor): Promise<void> {
  await page.route(`${COGNITO}/oauth2/token`, (route) =>
    route.fulfill({
      headers: { ...cors(route.request()), "content-type": "application/json" },
      body: JSON.stringify({ id_token: "fake-id-token", refresh_token: "fake-refresh-token", expires_in: 3600 }),
    }),
  );
  await page.route(`${API}/**`, (route) => {
    const request = route.request();
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers: cors(request) });
    const me = new URL(request.url()).pathname === "/v1/me" && visitor === "in";
    return route.fulfill({
      status: me ? 200 : 401,
      headers: { ...cors(request), "content-type": "application/json" },
      body: JSON.stringify(me ? ME : { error: { code: "unauthorized", message: "no" } }),
    });
  });
  if (visitor !== "out") {
    await page.addInitScript((key) => {
      window.localStorage.setItem(key, "e2e-refresh-token");
    }, REFRESH_KEY);
  }
  await page.goto(path);
}

const header = (page: Page) => page.getByRole("banner");
const tabBar = (page: Page) => page.getByRole("navigation", { name: "Primary" });

async function shoot(page: Page, name: string): Promise<void> {
  if (!SHOT_DIR) return;
  const width = String(page.viewportSize()?.width ?? 0);
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await page.screenshot({ path: `${SHOT_DIR}/${name}-${width}-${scheme}.png` });
  }
  await page.emulateMedia({ colorScheme: "light" });
}

const PAGES = [
  { name: "landing", path: "/en" },
  { name: "sources", path: "/en/sources" },
  { name: "faq", path: "/en/faq" },
  // v0-38: the 404 is framed by the same SiteChrome, so it follows the session too.
  { name: "not-found", path: "/en/this-page-does-not-exist" },
] as const;

for (const { name, path } of PAGES) {
  test(`${name}: the public header signed out, the app header signed in, at the same height`, async ({
    page,
  }, testInfo) => {
    await open(page, path, "out");
    await expect(header(page).getByRole("link", { name: "Sign in", exact: true })).toBeVisible();
    await expect(tabBar(page)).toHaveCount(0);
    const outHeight = (await header(page).boundingBox())?.height;
    await shoot(page, `${name}-signed-out`);

    await open(page, path, "in");
    if (testInfo.project.name === "phone") {
      // The phone bar is the app's: no Sign in, and the tab bar is the navigation.
      await expect(tabBar(page).getByRole("link", { name: "Today" })).toHaveAttribute("href", "/en/today");
      // Four tabs and no Menu tab (maintainer design decision, 2026-12-10, DECISIONS.md): the header Menu opens the panel.
      await expect(tabBar(page).getByRole("link")).toHaveCount(4);
      await expect(tabBar(page).getByRole("button")).toHaveCount(0);
    } else {
      const nav = header(page).getByRole("navigation", { name: "Main" });
      await expect(nav.getByRole("link", { name: "Today", exact: true })).toHaveAttribute("href", "/en/today");
      await expect(nav.getByRole("link", { name: "My applications" })).toBeVisible();
      await expect(nav.getByRole("link", { name: "Countries" })).toHaveCount(0);
      await expect(header(page).getByRole("button", { name: /^A/ })).toBeVisible();
    }
    await expect(header(page).getByRole("link", { name: "Sign in", exact: true })).toHaveCount(0);
    // No layout shift: the app header takes the public header's height.
    expect((await header(page).boundingBox())?.height).toBe(outHeight);
    await shoot(page, `${name}-signed-in`);
  });
}

test("sources, phone: the app's menu, signed in", async ({ page }, testInfo) => {
  skipWhen(testInfo.project.name !== "phone", "the menu button is the phone bar's");
  await open(page, "/en/sources", "in");
  await expect(tabBar(page)).toBeVisible();
  await header(page).getByRole("button", { name: "Open menu" }).click();
  const menu = page.getByRole("dialog");
  await expect(menu.getByText("ana@example.test")).toBeVisible();
  await expect(menu.getByRole("button", { name: "Sign out" })).toBeVisible();
  await shoot(page, "sources-menu-signed-in");
});

test("a stored session the API refuses: the signed-out header, no redirect", async ({ page }) => {
  await open(page, "/en/sources", "stale");
  await expect(header(page).getByRole("link", { name: "Sign in", exact: true })).toBeVisible();
  await expect(tabBar(page)).toHaveCount(0);
  await expect(page).toHaveURL(`${BASE_URL}/en/sources`);
});

test("a signed-in visitor who opens sign-in goes straight on, to the return path", async ({ page }) => {
  await open(page, "/en/sign-in?return=%2Fen%2Fsettings", "in");
  await page.waitForURL(`${BASE_URL}/en/settings`);
  expect(new URL(page.url()).pathname).toBe("/en/settings");
});

test("a signed-out visitor keeps the sign-in page", async ({ page }) => {
  await open(page, "/en/sign-in", "out");
  await expect(page.getByRole("button", { name: /Continue with Google/ })).toBeVisible();
  await expect(page).toHaveURL(`${BASE_URL}/en/sign-in`);
});

// The "Continue with Google" calls to action follow the stored session: Go to Today, same button, same place.
const CTAS = [
  { name: "hero", path: "/en", scope: "main section" },
  { name: "how-it-works", path: "/en/how-it-works", scope: "main" },
] as const;

for (const cta of CTAS) {
  test(`${cta.name}: Continue with Google signed out, Go to Today signed in, in the same place`, async ({ page }) => {
    await open(page, cta.path, "out");
    const out = page.locator(cta.scope).first().getByRole("link", { name: "Continue with Google", exact: true });
    await expect(out).toHaveAttribute("href", "/en/sign-in");
    const outBox = await out.boundingBox();
    await open(page, cta.path, "in");
    const into = page.locator(cta.scope).first().getByRole("link", { name: "Go to Today", exact: true });
    await expect(into).toHaveAttribute("href", "/en/today");
    await expect(page.getByRole("link", { name: "Continue with Google", exact: true })).toHaveCount(0);
    const inBox = await into.boundingBox();
    const place = (box: typeof inBox): string =>
      [box?.x, box?.y, box?.width, box?.height].map((v) => Math.round(v ?? -1)).join(",");
    expect(place(inBox)).toBe(place(outBox));
  });
}
