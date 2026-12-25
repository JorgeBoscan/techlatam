// v1-70: the name line and the two initials in the desktop account menu and the phone drawer, against
// docs/design/pages/Today.dc.html (menu header: padding 10px 12px 8px, column, gap 2px, strong 15px over a 13px muted
// email; drawer row: 40px avatar, gap 12px, padding 4px 4px 12px, same strong and span), in the REAL-mode build with a
// mocked `GET /v1/me` (a named session, an unnamed one, a 100-character name). The sign-in page subtitle is checked
// against SignIn.dc.html:43. Screenshots (390 and 1440, light and dark) go to e2e/design/out/menu-display-name/.
import type { Locator, Page, Request } from "@playwright/test";
import { expect, test } from "@playwright/test";

const BASE_URL = `http://127.0.0.1:${process.env["E2E_REAL_PORT"] ?? "0"}`;
const API = "https://api.e2e.test";
const COGNITO = "https://auth.example.test";
const SHOT_DIR = "e2e/design/out/menu-display-name";
const LONG_NAME = `${"Maximiliano ".repeat(8)}Zapata`.slice(0, 100);

test.use({ baseURL: BASE_URL });

const ME = {
  id: "00000000-0000-4000-8000-000000000999",
  email: "dev-user@example.test",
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

/** Opens /en/sources signed in; `me` is what GET /v1/me answers (a promise lets a test hold the answer back). */
async function open(page: Page, me: Record<string, unknown>, hint?: string, gate?: Promise<void>): Promise<void> {
  await page.route(`${COGNITO}/oauth2/token`, (route) =>
    route.fulfill({
      headers: { ...cors(route.request()), "content-type": "application/json" },
      body: JSON.stringify({ id_token: "fake-id-token", refresh_token: "fake-refresh-token", expires_in: 3600 }),
    }),
  );
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers: cors(request) });
    await gate;
    return route.fulfill({
      status: new URL(request.url()).pathname === "/v1/me" ? 200 : 401,
      headers: { ...cors(request), "content-type": "application/json" },
      body: JSON.stringify(new URL(request.url()).pathname === "/v1/me" ? me : { error: { code: "unauthorized" } }),
    });
  });
  await page.addInitScript(
    ([hintValue]) => {
      window.localStorage.setItem("techlatam.refresh_token", "e2e-refresh-token");
      if (hintValue) window.localStorage.setItem("techlatam.session_hint", hintValue);
    },
    [hint],
  );
  await page.goto("/en/sources");
}

async function shoot(page: Page, name: string): Promise<void> {
  const width = String(page.viewportSize()?.width ?? 0);
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await page.screenshot({ path: `${SHOT_DIR}/${name}-${width}${scheme === "dark" ? "-dark" : ""}.png` });
  }
  await page.emulateMedia({ colorScheme: "light" });
}

const css = (loc: Locator, props: string[]): Promise<Record<string, string>> =>
  loc.evaluate((el, names) => {
    const style = getComputedStyle(el);
    return Object.fromEntries(names.map((n) => [n, style.getPropertyValue(n)]));
  }, props);

const header = (page: Page): Locator => page.getByRole("banner");

/** Opens the account menu (desktop) or the drawer (phone); returns the surface that holds the identity block. */
async function openMenu(page: Page, isPhone: boolean): Promise<Locator> {
  if (isPhone) {
    await header(page).getByRole("button", { name: "Open menu" }).click();
    return page.getByRole("dialog");
  }
  await header(page).locator("[data-account-menu]").click();
  return page.getByRole("menu", { name: "Account" });
}

async function noHorizontalScroll(page: Page): Promise<void> {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

test("a named session: the name over the email, two initials, per Today.dc.html", async ({ page }, info) => {
  const phone = info.project.name === "phone";
  await open(page, { ...ME, display_name: "Dev User" });
  const surface = await openMenu(page, phone);
  const strong = surface.locator("strong");
  await expect(strong).toHaveText("Dev User");
  const email = strong.locator("xpath=following-sibling::span");
  await expect(email).toHaveText("dev-user@example.test");
  expect(await css(strong, ["font-size", "font-weight"])).toEqual({ "font-size": "15px", "font-weight": "700" });
  expect((await css(email, ["font-size"]))["font-size"]).toBe("13px");
  const block = strong.locator("xpath=..");
  const box = await css(block, [
    "padding-top",
    "padding-right",
    "padding-bottom",
    "padding-left",
    "row-gap",
    "flex-direction",
  ]);
  if (phone) {
    // Drawer row: avatar 40px, gap 12px, padding 4px 4px 12px; the text column has no gap.
    const row = block.locator("xpath=..");
    expect(await css(row, ["column-gap", "padding-top", "padding-left", "padding-bottom"])).toEqual({
      "column-gap": "12px",
      "padding-top": "4px",
      "padding-left": "4px",
      "padding-bottom": "12px",
    });
    const avatar = surface.locator(".tl-avatar-initial").locator("xpath=..");
    const size = await avatar.boundingBox();
    expect([Math.round(size?.width ?? 0), Math.round(size?.height ?? 0)]).toEqual([40, 40]);
    expect(box["flex-direction"]).toBe("column");
    await expect(surface.locator(".tl-avatar-initial")).toHaveText("DU");
  } else {
    // Menu header: padding 10px 12px 8px, column, gap 2px; the menu is 260px wide.
    expect(box).toEqual({
      "padding-top": "10px",
      "padding-right": "12px",
      "padding-bottom": "8px",
      "padding-left": "12px",
      "row-gap": "2px",
      "flex-direction": "column",
    });
    expect(Math.round((await surface.boundingBox())?.width ?? 0)).toBe(260);
    await expect(header(page).locator("[data-account-menu] .tl-avatar-initial")).toHaveText("DU");
    const bar = await header(page).locator("[data-account-menu]").boundingBox();
    expect([Math.round(bar?.width ?? 0), Math.round(bar?.height ?? 0)]).toEqual([44, 44]);
  }
  await noHorizontalScroll(page);
  await shoot(page, "named-menu");
});

test("an unnamed session: no name element, the email's letter, as before", async ({ page }, info) => {
  const phone = info.project.name === "phone";
  await open(page, { ...ME, email: "dev-admin@example.test", role: "admin" });
  const surface = await openMenu(page, phone);
  await expect(surface.getByText("dev-admin@example.test")).toBeVisible();
  await expect(surface.locator("strong")).toHaveCount(0);
  await expect(
    surface.locator(".tl-avatar-initial").or(header(page).locator("[data-account-menu] .tl-avatar-initial")).first(),
  ).toHaveText("D");
  await noHorizontalScroll(page);
  await shoot(page, "unnamed-menu");
});

test("before the session is verified: the hint's two initials are painted, with no letter flash", async ({
  page,
}, info) => {
  const phone = info.project.name === "phone";
  let release = (): void => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const hint = JSON.stringify({ signedIn: true, initials: "DU", role: "user" });
  await open(page, { ...ME, display_name: "Dev User" }, hint, gate);
  // The API has not answered: the letters come from the hint and are already two (the phone bar has no avatar, its
  // drawer does).
  const surface = phone ? await openMenu(page, true) : header(page);
  const letters = surface.locator(".tl-avatar-initial").first();
  await expect
    .poll(() => letters.evaluate((el) => `${getComputedStyle(el, "::before").content}${el.textContent}`))
    .toContain("DU");
  await shoot(page, "pre-verify");
  release();
  await expect(letters).toHaveText("DU");
  const menu = phone ? surface : await openMenu(page, false);
  await expect(menu.locator("strong")).toHaveText("Dev User");
});

test("a 100-character name wraps inside the menu and the drawer, no overflow", async ({ page }, info) => {
  const phone = info.project.name === "phone";
  expect(LONG_NAME).toHaveLength(100);
  await open(page, { ...ME, display_name: LONG_NAME });
  const surface = await openMenu(page, phone);
  const strong = surface.locator("strong");
  await expect(strong).toHaveText(LONG_NAME);
  const [s, panel] = [await strong.boundingBox(), await surface.boundingBox()];
  expect(s?.height ?? 0).toBeGreaterThan(30); // more than one line: it wrapped
  expect((s?.x ?? 0) + (s?.width ?? 0)).toBeLessThanOrEqual((panel?.x ?? 0) + (panel?.width ?? 0));
  if (phone) {
    // The avatar keeps its 40px circle beside a name that wraps.
    const avatar = await surface.locator(".tl-avatar-initial").locator("xpath=..").boundingBox();
    expect([Math.round(avatar?.width ?? 0), Math.round(avatar?.height ?? 0)]).toEqual([40, 40]);
  }
  await noHorizontalScroll(page);
  await shoot(page, "long-name");
});

test("the sign-in page says we use the Google name and email, as SignIn.dc.html does", async ({ page }) => {
  await page.goto("/en/sign-in");
  const subtitle = page.getByText("Free. We only use your Google name and email for your account.");
  await expect(subtitle).toBeVisible();
  expect((await css(subtitle, ["font-size"]))["font-size"]).toBe("14px");
  await noHorizontalScroll(page);
  await shoot(page, "sign-in");
});
