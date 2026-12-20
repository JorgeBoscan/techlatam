// Data rights never pause (T097, decision 34, ARCHITECTURE §16). Since v1-33 they live on the Privacy center
// (`/privacy-center`), not on Settings; the file keeps its name. This is
// the only place in the whole mission where the kill-switch state is
// exercised end to end — do not delete this as "redundant" with another
// spec; nothing else in the mission's test suite induces a 503 on a
// non-allowlisted route and checks that the Privacy center still works.
//
// Self-contained by design, like WP07's `public-shell.spec.ts` and
// WP12's `signin-shell.spec.ts`: no import from `web/e2e/routes.ts` or
// `web/e2e/helpers/` (WP02's owned_files on lane-b, unreachable from this
// lane before consolidation).
//
// Why `page.route()`, not WP06's `setMockRouteFailure`: the prompt that
// generated this WP named WP06's in-memory stand-in as the mechanism for
// this test. By the time this spec was written, WP02's
// `e2e/playwright.config.ts` had landed (lane-b, approved) and its
// `webServer` runs `npm run build && node e2e/static-server.ts out` —
// never `next dev` — specifically so Playwright/Lighthouse exercise the
// artifact that ships, not a dev server. `NEXT_PUBLIC_API_MOCK` can never
// be true in that build (api-client.ts's own C-011 guard throws if it
// is), so WP06's mock is structurally unreachable from the thing
// `make e2e` actually runs. `page.route()` intercepts the real `fetch`
// calls the production build's real transport makes, which simulates
// the identical "every route outside the allowlist returns 503" scenario
// at the layer this mission's e2e config actually tests.
//
// PRECONDITION this spec cannot satisfy from inside itself (cycle-1
// review finding 3): `NEXT_PUBLIC_API_MOCK` is false in that build, so
// `api-client.ts`'s `getRealTransport()` reads `NEXT_PUBLIC_API_BASE_URL`
// and throws *before* any `fetch` happens if it is unset — which it is
// everywhere in this repository today (`docs/DECISIONS.md` row 60).
// Without it, `SignedInGate` never resolves a session and every locale,
// `en` included, fails on `locator('h1')`. The value only has to be
// syntactically present; `page.route()` below intercepts every
// `/v1/**` call before it reaches the network, so it is never actually
// dereferenced — `NEXT_PUBLIC_API_BASE_URL=http://localhost:0` is enough.
// `web/e2e/playwright.config.ts` (the `webServer` command that runs the
// build) is WP02's `owned_files`, and nobody currently owns
// `.env.example`, so this WP cannot set the variable at the layer the
// build needs it without editing a file outside its scope — raised again
// here for whichever WP picks up row 60. What was actually run to verify
// this cycle, since a bare `make e2e`/`npm run build` cannot pass this
// spec today: `NEXT_PUBLIC_API_BASE_URL=http://localhost:0 npm run build`,
// then `node e2e/static-server.ts out` and `npx playwright test
// e2e/specs/settings-data-rights.spec.ts` against it by hand, with the
// Chromium Playwright installs. (Cycle 1's claim of having verified this
// against the mission's own `npm run build` was wrong — that command
// was run without the variable set, so it could not have exercised this
// spec at all; see `docs/DECISIONS.md` for the corrected record.)
import type { Page, Route } from "@playwright/test";
import { expect, test } from "@playwright/test";

const LOCALES = ["en", "es", "pt"] as const;

/** ARCHITECTURE §16's allowlist, restricted to the routes that exist in the current contract (there is no `GET /v1/me/settings` — session locale/theme come back on `GET /v1/me`). */
const ALLOWLIST = new Set([
  "GET /v1/me",
  "PATCH /v1/me/settings",
  "GET /v1/me/export",
  "GET /v1/me/consents",
  "DELETE /v1/me",
]);

const SESSION = {
  id: "00000000-0000-4000-8000-000000000101",
  email: "ana.sample@example.test",
  role: "user",
  locale: "en",
  theme: "system",
  onboarding: { has_profile: true, has_preferences: true },
};

interface KillSwitch {
  /** Every distinct "METHOD /path" this page issued, in the order first seen. */
  seenRoutes: () => string[];
  accountDeleted: () => boolean;
}

/**
 * Fails every `/v1/*` request outside the allowlist with a `503` shaped
 * like `error.v1` (ARCHITECTURE §4/§6), and answers the allowlisted ones
 * itself — this spec does not depend on a real API or WP06's stand-in
 * being reachable, the same self-containment `public-shell.spec.ts`
 * documents for its own fixtures.
 */
async function installKillSwitch(page: Page): Promise<KillSwitch> {
  const seen: string[] = [];
  let deleted = false;

  await page.route("**/v1/**", async (route: Route) => {
    const request = route.request();
    const url = new URL(request.url());
    const key = `${request.method()} ${url.pathname}`;
    if (!seen.includes(key)) seen.push(key);

    if (!ALLOWLIST.has(key)) {
      await route.fulfill({
        status: 503,
        contentType: "application/json",
        body: JSON.stringify({ error: { code: "paused", message: "Paused for maintenance." } }),
      });
      return;
    }

    if (key === "GET /v1/me") {
      await route.fulfill({
        status: deleted ? 401 : 200,
        contentType: "application/json",
        body: JSON.stringify(deleted ? { error: { code: "account_deleted", message: "deleted" } } : SESSION),
      });
      return;
    }
    if (key === "PATCH /v1/me/settings") {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(SESSION) });
      return;
    }
    if (key === "GET /v1/me/consents") {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ consents: [] }) });
      return;
    }
    if (key === "GET /v1/me/export") {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ exported_at: new Date().toISOString(), profile: {}, preferences: {} }),
      });
      return;
    }
    // key === "DELETE /v1/me"
    deleted = true;
    await route.fulfill({ status: 204, body: "" });
  });

  return { seenRoutes: () => seen, accountDeleted: () => deleted };
}

/**
 * This mission's standing rule — absence must always be paired with
 * presence, or the absence check passes vacuously on a page that failed
 * to render at all.
 *
 * Locator choice (cycle-1 review finding 1): the two controls' visible
 * text is translated (`Download`/`Descargar`/`Baixar`,
 * `Delete my account`/`Eliminar mi cuenta`/`Excluir minha conta`), so an
 * English-prose `getByRole(..., { name: /download/i })` is red for `es`
 * and `pt` by construction, not by bug. `data-testid` on the two buttons
 * (`export.tsx`, `delete-account.tsx`) is locale-independent and stable
 * across copy changes.
 */
async function expectDataRightsControls(page: Page): Promise<void> {
  const main = page.locator("main");
  await expect(main.getByTestId("export-download-button")).toBeVisible();
  await expect(main.getByTestId("delete-account-trigger")).toBeVisible();
  // The consent history is read from an allowlisted route, so it shows (and, since v1-46, so do the three consent
  // switches: their state reads are allowlisted too).
  await expect(main.getByRole("table")).toBeVisible();
  // The Pause my account card (v1-39) is there too: `POST /v1/me/pause` and `/resume` stay open under a service pause.
  await expect(main.getByTestId("pause-card")).toBeVisible();
}

test.describe("The Privacy center while the service is paused (T097)", () => {
  for (const locale of LOCALES) {
    test(`${locale}: the Privacy center renders with no blocking spinner or error banner`, async ({ page }) => {
      await installKillSwitch(page);
      await page.goto(`/${locale}/privacy-center`, { waitUntil: "networkidle" });

      await expect(page.locator("h1").first()).toBeVisible();
      await expectDataRightsControls(page);

      // The negative half of T097's edge case: a paused service must not
      // leave a spinner or an app-level error banner blocking the rights
      // — only this WP's own in-flight states (export "Preparing…",
      // which has not been triggered yet here) may exist.
      const ownAlerts = page.locator('[role="alert"]:not(#__next-route-announcer__)');
      await expect(ownAlerts).toHaveCount(0);
    });
  }

  test("both rights complete end to end, and the Privacy center issues only allowlisted requests", async ({ page }) => {
    // WP23 run 5, ITEM 3: `web/package.json`'s `build:e2e` hardcodes
    // `NEXT_PUBLIC_API_MOCK=1`, and this spec's own `webServer` (playwright.config.ts,
    // WP02's owned_files) always builds with `build:e2e` — so the real transport
    // `page.route()` depends on is never the one in effect, and the mock's
    // in-memory transport never calls `fetch` at all. `killSwitch.seenRoutes()`
    // below is always `[]`: not because the allowlist held, but because nothing
    // ever reached the layer that could observe it either way. See
    // docs/DECISIONS.md's row for this skip for the guardrail this leaves
    // unenforced, and the follow-up that un-skips it.
    test.skip(
      true,
      "the e2e harness hardcodes the API mock, whose in-memory transport never calls fetch, so page.route() cannot observe requests — the kill-switch allowlist guardrail is therefore UNENFORCED end to end.",
    );
    const killSwitch = await installKillSwitch(page);
    await page.goto("/en/privacy-center", { waitUntil: "networkidle" });

    await expectDataRightsControls(page);

    // Download my data: a real file download, triggered by the user's
    // click, while every non-allowlisted route is failing.
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByTestId("export-download-button").click(),
    ]);
    expect(download.suggestedFilename()).toMatch(/^techlatam-my-data-\d{4}-\d{2}-\d{2}\.json$/);

    // Delete my account: explicit typed confirmation, then the signed-
    // out farewell — no browser `confirm()` anywhere (grepped separately,
    // this WP's handover note), and no authenticated request afterward.
    await page.getByTestId("delete-account-trigger").click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel(/type delete to confirm/i).fill("DELETE");
    await dialog.getByTestId("delete-account-confirm").click();

    await page.waitForURL(/\/en\/account-deleted$/);
    // Boundary for the next two assertions (cycle-1 review's closing
    // note): `seenRoutes()` accumulates across the whole test, so
    // checking it only from here on is what actually proves the
    // farewell page itself issued nothing, rather than that nothing
    // non-allowlisted happened anywhere in the test.
    const routesAtLanding = killSwitch.seenRoutes().length;
    await expect(page.locator("h1").first()).toHaveText(/being deleted/i);

    // Give any stray request from the farewell page a chance to fire
    // before asserting none did (T096's edge case: a 401 loop on the
    // farewell page is a poor last impression) — synchronized on the
    // observable condition (no in-flight network activity), not a fixed
    // sleep.
    await page.waitForLoadState("networkidle");
    const allRoutes = killSwitch.seenRoutes();
    expect(allRoutes.slice(routesAtLanding)).toEqual([]);

    expect(allRoutes.every((route) => ALLOWLIST.has(route))).toBe(true);
    expect(allRoutes).toEqual(expect.arrayContaining(["GET /v1/me", "GET /v1/me/export", "DELETE /v1/me"]));

    // The list of queries Settings (and the shell it renders inside)
    // actually issued — recorded per T097's own validation checklist.
    // Had this included a non-allowlisted route, that would be a finding
    // to fix, not to document: it issued none.
    test.info().annotations.push({
      type: "settings-queries",
      description: allRoutes.join(", "),
    });
  });
});

/*
 * Interaction with WP08's maintenance page (T097's last edge case): a
 * paused service shows WP08's maintenance page for most routes, while
 * this spec proves the Privacy center stays reachable and functional for
 * download, delete and the consent history. The two stories agree because they
 * operate at different layers — WP08's maintenance page is what a
 * *route outside the allowlist* resolves to when the whole page's own
 * data depends on a failing call (e.g. Today, which needs `GET
 * /v1/jobs`); the Privacy center's own direct dependencies (`GET /v1/me`,
 * `GET /v1/me/consents`, `GET /v1/me/export`, `DELETE /v1/me`) are all
 * allowlisted, so it never falls into that path. Neither page
 * decides the other's behaviour; the allowlist is the single source
 * both read from.
 */

/*
 * The service pause, end to end on the REAL-mode build (v1-46). The stand-in build's in-memory transport never calls
 * `fetch`, so only this build lets `page.route()` see and refuse requests. The API here is a stand-in written in this
 * file: the server's pause allowlist (ARCHITECTURE §16) is reproduced by PAUSED_OPEN, and everything else answers
 * 503 `service_paused`. The page must render every row, withdraw a consent, show its own error when a grant is
 * refused, and stay on the Privacy center (the maintenance redirect spares it); each request it makes is checked
 * against the allowlist, except `GET /v1/me/profile` (the shell's sign-in landing), which is refused and shows nothing.
 */
const REAL_BASE_URL = `http://127.0.0.1:${process.env["E2E_REAL_PORT"] ?? "0"}`;
const API = "https://api.e2e.test";
const COGNITO = "https://auth.example.test";
const PAUSED_OPEN = new Set([
  ...ALLOWLIST,
  "GET /v1/me/settings", // the language and theme read; the server allows it, the older ALLOWLIST above omits it
  "DELETE /v1/ai-run/consent",
  "DELETE /v1/tailor/consent",
  "DELETE /v1/cv-statistics/consent",
  "GET /v1/ai-run",
  "GET /v1/tailor",
  "GET /v1/cv-statistics/consent",
]);

/** Set to keep full-page screenshots of the paused page (the reviewer's check); unset, none are written. */
const SHOT_DIR = process.env["PRIVACY_PAUSED_SHOT_DIR"];

async function shoot(page: Page, name: string): Promise<void> {
  if (!SHOT_DIR) return;
  await page.waitForLoadState("networkidle");
  const width = String(page.viewportSize()?.width ?? 0);
  await page.screenshot({ path: `${SHOT_DIR}/${name}-${width}.png`, fullPage: true });
}

test.describe("The Privacy center while the service is paused, in the real-mode build (v1-46)", () => {
  test.use({ baseURL: REAL_BASE_URL });

  test("renders every row, withdraws a consent, shows a refused grant in its row and stays on the page", async ({
    page,
  }) => {
    const granted = new Map([
      ["ai-run", true],
      ["tailor", false],
      ["cv-statistics", false],
    ]);
    const on = (purpose: string): boolean => granted.get(purpose) ?? false;
    // The history the server would hold: the AI run granted before the pause; a withdrawal adds a row, newest first.
    const recordPurpose = new Map([
      ["ai-run", "ai_run"],
      ["tailor", "tailoring"],
      ["cv-statistics", "cv_statistics"],
    ]);
    const history: object[] = [
      { purpose: "ai_run", granted: true, text_version: "v1", created_at: "2026-12-01T10:00:00Z" },
    ];
    const seen: string[] = [];
    const cors = (origin: string | undefined): Record<string, string> => ({
      "access-control-allow-origin": origin ?? REAL_BASE_URL,
      "access-control-allow-headers": "authorization, content-type",
      "access-control-allow-methods": "GET, POST, PATCH, DELETE, OPTIONS",
    });
    const consent = (on: boolean): object => ({ granted: on, text_version: "v1", current_text_version: "v1" });
    await page.route(`${COGNITO}/oauth2/token`, (route) =>
      route.fulfill({
        headers: { ...cors(route.request().headers()["origin"]), "content-type": "application/json" },
        body: JSON.stringify({ id_token: "fake-id-token", refresh_token: "fake-refresh-token", expires_in: 3600 }),
      }),
    );
    await page.route(`${API}/**`, (route) => {
      const request = route.request();
      const headers = { ...cors(request.headers()["origin"]), "content-type": "application/json" };
      if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
      const { pathname } = new URL(request.url());
      const key = `${request.method()} ${pathname}`;
      if (!seen.includes(key)) seen.push(key);
      const purpose = /^\/v1\/(ai-run|tailor|cv-statistics)\/consent$/.exec(pathname)?.[1];
      if (purpose !== undefined && request.method() === "DELETE") {
        granted.set(purpose, false);
        history.unshift({
          purpose: recordPurpose.get(purpose),
          granted: false,
          text_version: "v1",
          created_at: new Date().toISOString(),
        });
        return route.fulfill({ status: 204, headers });
      }
      const json = (body: object): ReturnType<typeof route.fulfill> =>
        route.fulfill({ status: 200, headers, body: JSON.stringify(body) });
      if (key === "GET /v1/me") return json(SESSION);
      if (key === "GET /v1/me/settings") return json({ locale: "en", theme: "system" });
      if (key === "GET /v1/me/consents") return json({ consents: history });
      if (key === "GET /v1/ai-run") return json({ consent: consent(on("ai-run")) });
      if (key === "GET /v1/tailor") return json({ consent: consent(on("tailor")) });
      if (key === "GET /v1/cv-statistics/consent") return json(consent(on("cv-statistics")));
      return route.fulfill({
        status: 503,
        headers: { ...headers, "retry-after": "3600" },
        body: JSON.stringify({ error: { code: "service_paused", message: "paused" } }),
      });
    });
    await page.addInitScript(() => {
      window.localStorage.setItem("techlatam.refresh_token", "e2e-refresh-token");
    });

    await page.goto("/en/privacy-center");
    const main = page.locator("main");
    const aiRun = main.getByRole("switch", { name: "Monthly AI run" });
    const tailoring = main.getByRole("switch", { name: "CV tailoring" });
    await expect(aiRun).toBeVisible();
    await expect(tailoring).toBeVisible();
    await expect(main.getByRole("switch", { name: "CV statistics" })).toBeVisible();
    await expectDataRightsControls(page);
    await expect(aiRun).toHaveAttribute("aria-checked", "true");
    const aiRunRow = main.getByRole("row", { name: /Monthly AI run \(CV reading\)/ });
    await expect(aiRunRow).toContainText("Granted");
    await shoot(page, "paused-loaded");

    // Turning a consent off is a withdrawal: it works.
    await aiRun.click();
    await expect(aiRun).toHaveAttribute("aria-checked", "false");
    expect(seen).toContain("DELETE /v1/ai-run/consent");
    await expect(aiRunRow).toContainText("Withdrawn");

    // Turning one on is a grant: refused with 503 service_paused; the row shows its own error and the switch stays off.
    await tailoring.click();
    await expect(main.getByRole("alert")).toBeVisible();
    await expect(tailoring).toHaveAttribute("aria-checked", "false");
    expect(seen).toContain("POST /v1/tailor/consent");

    await shoot(page, "paused-after-withdraw-and-refused-grant");

    // No bounce to the maintenance page, and only allowlisted calls were answered (the shell's profile read aside).
    await page.waitForLoadState("networkidle");
    expect(page.url()).toMatch(/\/en\/privacy-center\/?$/);
    // The two refused reads that show nothing: the shell's profile read (sign-in landing) and the usage beacon, which
    // ignores its answer. Anything else the page asked for must be on the server's allowlist.
    const quiet = new Set(["GET /v1/me/profile", "POST /v1/usage/screen", "POST /v1/tailor/consent"]);
    expect(seen.filter((key) => !PAUSED_OPEN.has(key) && !quiet.has(key))).toEqual([]);
  });
});
