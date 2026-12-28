// Sign-in in the REAL-mode build (WP09, FR-001, FR-014, SC-007): no stand-in API, fake sign-in settings baked in by
// `npm run build:e2e-real`, served on its own port (playwright.config.ts, second webServer entry). Nothing leaves the
// machine: the sign-in host (auth.example.test) and the API host (api.e2e.test) are `.test` names that page.route
// answers, so this can never reach a real Cognito or API.
import { createHash } from "node:crypto";

import type { Locator, Page, Request, Route } from "@playwright/test";
import { expect, test } from "@playwright/test";

const BASE_URL = `http://127.0.0.1:${process.env["E2E_REAL_PORT"] ?? "0"}`;
const API = "https://api.e2e.test";
const COGNITO = "https://auth.example.test";
const REFRESH_KEY = "techlatam.refresh_token";
const ID_TOKEN = "fake-id-token-1";
const NEXT_ID_TOKEN = "fake-id-token-2";

test.use({ baseURL: BASE_URL });

interface Seen {
  tokenBodies: URLSearchParams[];
  apiAuthorization: (string | undefined)[];
  /** Every API call: the method, the path and whether it carried a token. */
  apiCalls: { method: string; path: string; signed: boolean }[];
  /** The `logout_uri` of every hosted sign-out. */
  logouts: string[];
}

const ME = {
  id: "00000000-0000-4000-8000-000000000999",
  email: "fake.person@example.test",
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

/** The fake API: GET /v1/me is answered only with a bearer token, like the real one; everything else is a 404. */
async function fakeApi(page: Page, seen: Seen, me: typeof ME = ME): Promise<void> {
  await page.route(`${API}/**`, async (route: Route) => {
    const request = route.request();
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers: cors(request) });
    const authorization = request.headers()["authorization"];
    seen.apiAuthorization.push(authorization);
    seen.apiCalls.push({
      method: request.method(),
      path: new URL(request.url()).pathname,
      signed: authorization !== undefined,
    });
    const isMe = new URL(request.url()).pathname === "/v1/me";
    const known = isMe && authorization !== undefined;
    let status = 404;
    if (isMe) status = known ? 200 : 401;
    return route.fulfill({
      status,
      headers: { ...cors(request), "content-type": "application/json" },
      body: JSON.stringify(known ? me : { error: { code: "not_found", message: "not found" } }),
    });
  });
}

type TokenAnswer = "ok" | "next" | "network" | "refused";

/** The fake sign-in host. `answers` is what each token request gets, in order; the last one repeats. */
async function fakeCognito(page: Page, seen: Seen, answers: TokenAnswer[]): Promise<void> {
  await page.route(`${COGNITO}/oauth2/authorize*`, (route) => {
    const state = new URL(route.request().url()).searchParams.get("state") ?? "";
    return route.fulfill({
      status: 302,
      headers: { location: `${BASE_URL}/auth/callback?code=fake-code&state=${encodeURIComponent(state)}` },
    });
  });
  // Cognito's hosted sign-out: ends its session, then goes to `logout_uri` (which must be a registered address; here
  // the site is served from BASE_URL, not the https://e2e.test the build knows).
  await page.route(`${COGNITO}/logout*`, (route) => {
    seen.logouts.push(new URL(route.request().url()).searchParams.get("logout_uri") ?? "");
    const target = new URL(seen.logouts.at(-1) ?? "");
    return route.fulfill({ status: 302, headers: { location: `${BASE_URL}${target.pathname}${target.search}` } });
  });
  await page.route(`${COGNITO}/oauth2/token`, (route) => {
    const request = route.request();
    seen.tokenBodies.push(new URLSearchParams(request.postData() ?? ""));
    const answer = answers[Math.min(seen.tokenBodies.length, answers.length) - 1] ?? "ok";
    if (answer === "network") return route.abort("failed");
    const refused = answer === "refused";
    return route.fulfill({
      status: refused ? 400 : 200,
      headers: { ...cors(request), "content-type": "application/json" },
      body: JSON.stringify(
        refused
          ? { error: "invalid_grant" }
          : {
              id_token: answer === "next" ? NEXT_ID_TOKEN : ID_TOKEN,
              refresh_token: "fake-refresh-token",
              expires_in: 3600,
            },
      ),
    });
  });
}

const grants = (seen: Seen): (string | null)[] => seen.tokenBodies.map((body) => body.get("grant_type"));

// Landing on the return path is a full page load, and a page load with a stored refresh token starts by refreshing it
// (`restore`), so every sign-in below is followed by one `refresh_token` call before the test's own steps.
function newSeen(): Seen {
  return { tokenBodies: [], apiAuthorization: [], apiCalls: [], logouts: [] };
}

/**
 * The hydrated "Continue with Google" button. Before hydration the static fallback draws an identical button with no
 * handler, so a click that wins that race does nothing and the page stays on sign-in; only the hydrated button carries
 * `data-starts-sign-in`, so clicks wait for it (the same wait as e2e/helpers/sign-in.ts for the mock build's link).
 */
function continueWithGoogle(page: Page): Locator {
  return page.locator("main button[data-starts-sign-in]", { hasText: "Continue with Google" });
}

async function signIn(page: Page, seen: Seen): Promise<URL> {
  let authorizeUrl: URL | undefined;
  page.on("request", (request) => {
    if (request.url().startsWith(`${COGNITO}/oauth2/authorize`)) authorizeUrl = new URL(request.url());
  });
  await page.goto("/en/sign-in?return=%2Fen%2Fsettings");
  await continueWithGoogle(page).click();
  await expect(page).toHaveURL(`${BASE_URL}/en/settings`);
  // Settled: the landing page's own refresh is done and the signed-in session has been read.
  await expect.poll(() => grants(seen)).toEqual(["authorization_code", "refresh_token"]);
  await expect
    .poll(
      () =>
        seen.apiAuthorization.includes(`Bearer ${ID_TOKEN}`) ||
        seen.apiAuthorization.includes(`Bearer ${NEXT_ID_TOKEN}`),
    )
    .toBe(true);
  if (authorizeUrl === undefined) throw new Error("the browser never went to the authorize address");
  return authorizeUrl;
}

test("signs in through the hosted page: PKCE, the code exchange, the ID token on the API call, the return path", async ({
  page,
}) => {
  const seen = newSeen();
  await fakeApi(page, seen);
  await fakeCognito(page, seen, ["ok", "ok"]);
  const authorize = await signIn(page, seen);

  expect(authorize.searchParams.get("code_challenge_method")).toBe("S256");
  expect(authorize.searchParams.get("redirect_uri")).toBe("https://e2e.test/auth/callback");
  const body = seen.tokenBodies[0];
  expect(body?.get("grant_type")).toBe("authorization_code");
  expect(body?.get("code")).toBe("fake-code");
  const challenge = createHash("sha256")
    .update(body?.get("code_verifier") ?? "")
    .digest("base64url");
  expect(challenge).toBe(authorize.searchParams.get("code_challenge"));
  await expect.poll(() => seen.apiAuthorization.includes(`Bearer ${ID_TOKEN}`)).toBe(true);
  // Every API call after the exchange carries the ID token; the only call without one is the first, signed-out read.
  expect(seen.apiAuthorization.filter((value) => value !== undefined && value !== `Bearer ${ID_TOKEN}`)).toEqual([]);
  // The one-time code and state are gone from the address; the refresh token is kept in localStorage, for every tab
  // (v0-29), and nothing of the sign-in is left in the tab's sessionStorage.
  expect(page.url()).not.toMatch(/code=|state=/);
  expect(await page.evaluate((key) => localStorage.getItem(key), REFRESH_KEY)).toBe("fake-refresh-token");
  expect(await page.evaluate(() => Object.keys(sessionStorage))).toEqual([]);
});

test("a double click on Continue with Google starts one authorize redirect, and sign-in finishes (v0-27)", async ({
  page,
}) => {
  const seen = newSeen();
  await fakeApi(page, seen);
  await fakeCognito(page, seen, ["ok", "ok"]);
  const authorizes: string[] = [];
  page.on("request", (request) => {
    if (request.url().startsWith(`${COGNITO}/oauth2/authorize`)) authorizes.push(request.url());
  });
  await page.goto("/en/sign-in?return=%2Fen%2Fsettings");
  await continueWithGoogle(page).dblclick();
  await expect(page).toHaveURL(`${BASE_URL}/en/settings`);
  expect(authorizes).toHaveLength(1);
  expect(grants(seen)[0]).toBe("authorization_code");
});

// SignIn.dc.html (and every render) sets `cursor: pointer` on what can be clicked. Tailwind's preflight resets a
// <button> to the default arrow, so one base rule in globals.css gives it back; a disabled control keeps no pointer.
test("a button shows the pointer cursor, and a disabled one does not (the render's cursor: pointer)", async ({
  page,
}, testInfo) => {
  // A touch device has no cursor: Chromium's phone emulation reports none.
  test.skip(testInfo.project.name === "phone", "a phone has no mouse cursor");
  await page.goto("/en/sign-in");
  // A computed style read once, right after navigation, can come back empty before the page is styled: wait for the
  // value itself. The pointer on the enabled buttons also shows the stylesheet applied, so the disabled check below
  // cannot pass only because no rule had arrived yet.
  await expect(page.getByRole("button", { name: "Continue with Google" })).toHaveCSS("cursor", "pointer");
  await expect(
    page.getByRole("banner").getByRole("button", { name: "Switch light or dark theme" }).locator("visible=true"),
  ).toHaveCSS("cursor", "pointer");
  const disabled = await page.evaluate(() => {
    const b = document.createElement("button");
    b.disabled = true;
    document.body.append(b);
    return getComputedStyle(b).cursor;
  });
  expect(disabled).not.toBe("pointer");
});

test("a reload stays signed in by refreshing the stored refresh token", async ({ page }) => {
  const seen = newSeen();
  await fakeApi(page, seen);
  await fakeCognito(page, seen, ["ok", "ok", "next"]);
  await signIn(page, seen);
  await page.reload();

  await expect.poll(() => seen.apiAuthorization.includes(`Bearer ${NEXT_ID_TOKEN}`)).toBe(true);
  await expect.poll(() => grants(seen)).toEqual(["authorization_code", "refresh_token", "refresh_token"]);
  await expect(page).toHaveURL(`${BASE_URL}/en/settings`);
});

test("a refresh that fails on the network is retried once, and the person stays signed in (FR-014, SC-007)", async ({
  page,
}) => {
  const seen = newSeen();
  await fakeApi(page, seen);
  await fakeCognito(page, seen, ["ok", "ok", "network", "next"]);
  await signIn(page, seen);
  await page.reload();

  await expect.poll(() => seen.apiAuthorization.includes(`Bearer ${NEXT_ID_TOKEN}`)).toBe(true);
  // The network failure and its one retry are the 3rd and 4th token calls; there is no 5th.
  await expect
    .poll(() => grants(seen))
    .toEqual(["authorization_code", "refresh_token", "refresh_token", "refresh_token"]);
  await expect(page).toHaveURL(`${BASE_URL}/en/settings`);
});

test("a refresh the sign-in service refuses signs out at once, with no retry, ends the hosted session, and returns after the next sign-in (v0-38)", async ({
  page,
}) => {
  const seen = newSeen();
  await fakeApi(page, seen);
  await fakeCognito(page, seen, ["ok", "ok", "refused", "ok", "ok"]);
  await signIn(page, seen);
  await page.reload();

  // The hosted sign-out comes first (its cookie would sign the same account straight back in), and it comes back to the
  // exact registered sign-in address: the page to return to waits in sessionStorage, not in the address.
  await expect(page).toHaveURL(`${BASE_URL}/en/sign-in`);
  expect(seen.logouts).toEqual(["https://e2e.test/en/sign-in"]);
  // One refusal is the 3rd token call. A retry would come before the sign-out, so none can follow it.
  expect(grants(seen)).toEqual(["authorization_code", "refresh_token", "refresh_token"]);
  expect(await page.evaluate((key) => localStorage.getItem(key), REFRESH_KEY)).toBeNull();

  await continueWithGoogle(page).click();
  await expect(page).toHaveURL(`${BASE_URL}/en/settings`);
  // One-shot: the kept page is gone once sign-in has started.
  expect(await page.evaluate(() => sessionStorage.getItem("techlatam.return_path"))).toBeNull();
});

/**
 * v1-76: what one signed-in app page load sends. Nothing goes to `/v1/me*` without a token (such a call got a 401 and
 * cost a second token request), the account's locale and theme come from `GET /v1/me` (no `GET /v1/me/settings`), there
 * is exactly one Cognito token request, and `GET /v1/me/profile` goes out only for an incomplete profile.
 */
async function reloadAndCount(
  page: Page,
  seen: Seen,
  profileReads: number,
): Promise<{ calls: Seen["apiCalls"]; tokens: number }> {
  const calls = seen.apiCalls.length;
  const tokens = seen.tokenBodies.length;
  await page.reload();
  await expect(page).toHaveURL(`${BASE_URL}/en/settings`);
  await expect.poll(() => seen.apiCalls.slice(calls).some((call) => call.path === "/v1/me" && call.signed)).toBe(true);
  // The profile read follows the session read: wait for the ones expected, so a slow run is not counted early.
  await expect
    .poll(() => seen.apiCalls.slice(calls).filter((call) => call.path === "/v1/me/profile").length)
    .toBeGreaterThanOrEqual(profileReads);
  await page.waitForLoadState("networkidle");
  return { calls: seen.apiCalls.slice(calls), tokens: seen.tokenBodies.length - tokens };
}

const INCOMPLETE = { ...ME, onboarding: { has_profile: false, has_preferences: false, profile_complete: false } };
const COMPLETE = { ...ME, onboarding: { has_profile: true, has_preferences: true, profile_complete: true } };

for (const [name, me, profileReads] of [
  ["a complete profile", COMPLETE, 0],
  ["an incomplete profile", INCOMPLETE, 1],
] as const) {
  test(`a signed-in app page load with ${name} sends no unsigned /v1/me call, no settings read, one token request and ${String(profileReads)} profile read (v1-76)`, async ({
    page,
  }) => {
    const seen = newSeen();
    await fakeApi(page, seen, me);
    await fakeCognito(page, seen, ["ok", "ok", "next"]);
    await signIn(page, seen);
    const { calls, tokens } = await reloadAndCount(page, seen, profileReads);

    expect(calls.filter((call) => call.path.startsWith("/v1/me") && !call.signed)).toEqual([]);
    expect(calls.filter((call) => call.method === "GET" && call.path === "/v1/me/settings")).toEqual([]);
    expect(calls.filter((call) => call.method === "GET" && call.path === "/v1/me")).toHaveLength(1);
    expect(calls.filter((call) => call.path === "/v1/me/profile")).toHaveLength(profileReads);
    expect(tokens).toBe(1);
  });
}

/** A second tab of the same browser, with the same fakes. */
async function secondTab(page: Page, seen: Seen, answers: TokenAnswer[]): Promise<Page> {
  const other = await page.context().newPage();
  await fakeApi(other, seen);
  await fakeCognito(other, seen, answers);
  return other;
}

test("a new tab is signed in: the refresh token is shared by every tab (v0-29)", async ({ page }) => {
  const seen = newSeen();
  await fakeApi(page, seen);
  await fakeCognito(page, seen, ["ok", "ok", "next"]);
  await signIn(page, seen);

  const other = await secondTab(page, seen, ["ok", "ok", "next"]);
  await other.goto("/en/settings");

  await expect.poll(() => grants(seen)).toEqual(["authorization_code", "refresh_token", "refresh_token"]);
  await expect.poll(() => seen.apiAuthorization.includes(`Bearer ${NEXT_ID_TOKEN}`)).toBe(true);
  await expect(other).toHaveURL(`${BASE_URL}/en/settings`);
});

test("signing out in one tab signs out the others (v0-29)", async ({ page }, testInfo) => {
  const seen = newSeen();
  await fakeApi(page, seen);
  await fakeCognito(page, seen, ["ok"]);
  await signIn(page, seen);
  const other = await secondTab(page, seen, ["ok"]);
  await other.route(`${COGNITO}/logout*`, (route) => route.fulfill({ status: 200, body: "signed out" }));
  await other.goto("/en/settings");
  await expect.poll(() => grants(seen).length).toBe(3);

  if (testInfo.project.name === "phone") {
    await other.getByRole("button", { name: "Open menu", exact: true }).click();
    await other.getByRole("dialog").getByRole("button", { name: "Sign out" }).click();
  } else {
    await other.getByRole("button", { name: /Account menu/ }).click();
    await other.getByRole("menuitem", { name: "Sign out" }).click();
  }

  await expect(page).toHaveURL(`${BASE_URL}/en/sign-in`);
  expect(seen.logouts).toContain("https://e2e.test/en/sign-in");
  expect(await page.evaluate((key) => localStorage.getItem(key), REFRESH_KEY)).toBeNull();
});
