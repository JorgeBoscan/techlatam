import { defineConfig, devices } from "@playwright/test";

// Serves the real static export (`npm run build:e2e` -> `web/out`), never
// `next dev` — a gate that passes against the dev server isn't testing
// the artifact that ships (web/AGENTS.md "Static export only"). The build
// is chained into webServer.command with `&&` so the server can never
// start serving before the build finishes (T006 edge case: a webServer
// that starts first would serve a stale export).
//
// `build:e2e`, not `build`: it is the same `next build`, with the
// in-memory stand-in API enabled (`NEXT_PUBLIC_API_MOCK=1` plus the
// explicit `NEXT_PUBLIC_E2E_MOCK_BUILD=1` opt-out of `api-client.ts`'s
// C-011 throw). Nothing here can reach a real API, so without the
// stand-in no session resolves and every `(app)` page renders blank —
// five of the six signed-in spec files already document that they assume
// a mock build. It also skips `check:no-job-text`, whose job is to keep
// fixtures out of what ships: this build is served to localhost and never
// deployed, and the production `npm run build` still runs that check
// unchanged. The same command also
// runs ../e2e/checks/scan-build-output.ts, which wires the NFR-005/NFR-009
// build-output checks (T104) into every build this config triggers, not
// just into a step run on request.
//
// Chromium only, on both projects below. Firefox and WebKit would triple
// this job's CI time for cross-browser coverage none of this mission's
// requirements (NFR-001..005, NFR-009) ask for — a deliberate scope
// decision, not an oversight.
// Overridable so several lane worktrees can run e2e concurrently. `reuseExistingServer`
// is on outside CI, and the port used to be a hard constant, so two lanes running at once
// silently shared ONE server - lane A's specs executing against lane B's build. Distinct
// ports per lane make that impossible. Default unchanged for single-lane and CI runs.
const PORT = Number(process.env["E2E_PORT"] ?? 4310);

export default defineConfig({
  testDir: "./specs",
  fullyParallel: true,
  // A retry hides a flake, and a flake in a responsive assertion is
  // usually a real layout race — never retry in CI.
  forbidOnly: !!process.env["CI"],
  retries: 0,
  reporter: "list",
  use: {
    baseURL: `http://127.0.0.1:${String(PORT)}`,
    trace: "on-first-retry",
    screenshot: "only-on-failure",
  },
  webServer: {
    // cwd is "..", i.e. web/, so these paths and `npm run build` resolve
    // the same way the other web/ commands in Makefile/ci.yml do.
    command: `npm run build:e2e && node e2e/checks/scan-build-output.ts out && node e2e/checks/static-server.ts out ${String(PORT)}`,
    cwd: "..",
    url: `http://127.0.0.1:${String(PORT)}`,
    reuseExistingServer: !process.env["CI"],
    timeout: 120_000,
    // NEXT_PUBLIC_API_BASE_URL is nowhere else in the repo
    // (docs/DECISIONS.md). It belongs here, not in `use.env` or a
    // globalSetup, because the build runs inside this same command via
    // `&&` and Next inlines NEXT_PUBLIC_* at build time, not at server
    // start — a var set only for the static-server process would compile
    // into a build that already baked in "missing". `webServer.env` is
    // the one place Playwright guarantees reaches that build invocation.
    env: {
      // Unused in practice: `build:e2e` enables the stand-in, so no
      // request ever leaves the page. It stays as a fail-closed backstop
      // for the case where the mock is somehow not in effect — an RFC
      // 2606 reserved TLD can never resolve, so such a request fails
      // instead of silently reaching a real host. (An earlier version of
      // this comment claimed "every spec intercepts it with page.route()";
      // that was never true — only settings-data-rights.spec.ts routes
      // anything, and the other specs relied on the mock build instead.)
      // eslint-disable-next-line sonarjs/no-clear-text-protocols -- never carries traffic; see above
      NEXT_PUBLIC_API_BASE_URL: "http://e2e-test.invalid",
    },
  },
  projects: [
    {
      // 390px is this project's test viewport; 360px is the supported
      // floor the layout must survive from (web/AGENTS.md: "every page
      // must work from 360 px"). WP19's responsive sweep (T099) is the
      // one that tests 360 explicitly — this project fixes one
      // representative phone size so every other WP's spec runs against
      // a stable, documented viewport instead of each picking its own.
      name: "phone",
      use: {
        ...devices["Desktop Chrome"],
        viewport: { width: 390, height: 844 },
        isMobile: true,
        hasTouch: true,
      },
    },
    {
      name: "desktop",
      use: {
        ...devices["Desktop Chrome"],
        viewport: { width: 1440, height: 900 },
      },
    },
  ],
});
