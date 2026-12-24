import { defineConfig, devices } from "@playwright/test";

// The design-fidelity tool's own config (mission v0-11). It lives next to the
// tool so web/e2e/playwright.config.ts and web/package.json stay untouched.
// Run: cd web && npx playwright test -c e2e/design/design.config.ts
//
// Same server as the main e2e config (the real static export, built with the
// in-memory stand-in API, never `next dev`) on its own port, so a lane can
// run both without sharing a server. Same two viewports.
const PORT = Number(process.env["E2E_DESIGN_PORT"] ?? 4320);

// The landing and landing-hero rows (screenshots.spec.ts) and interactions (landing*.spec.ts).
// A test's title path starts with its project's name, so the pattern anchors on the file and the row's own name.
const LANDING = /landing(-hero)?\.spec\.ts|screenshots\.spec\.ts landing(-hero)? /;

const DEVICES = [
  {
    name: "phone",
    // A test that turns JavaScript off runs once, on the project of its width (as in playwright.config.ts).
    grepInvert: /@js-off-desktop/,
    use: { ...devices["Desktop Chrome"], viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
  },
  {
    name: "desktop",
    grepInvert: /@js-off-phone/,
    use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } },
  },
];

export default defineConfig({
  testDir: ".",
  testMatch: ["screenshots.spec.ts", "interactions/**/*.spec.ts", "lib/**/*.spec.ts"],
  fullyParallel: true,
  forbidOnly: !!process.env["CI"],
  retries: 0,
  reporter: "list",
  // Inside out/ (git-ignored) but not out/ itself: Playwright empties its
  // outputDir at the start of a run, which would delete the screenshots.
  outputDir: "./out/.test-results",
  use: {
    baseURL: `http://127.0.0.1:${String(PORT)}`,
    reducedMotion: "no-preference",
  },
  webServer: {
    // cwd is web/, the same as the main e2e config.
    command: `npm run build:e2e && node e2e/checks/scan-build-output.ts out && node e2e/checks/static-server.ts out ${String(PORT)}`,
    cwd: "../..",
    url: `http://127.0.0.1:${String(PORT)}`,
    reuseExistingServer: !process.env["CI"],
    timeout: 120_000,
    env: {
      NEXT_PUBLIC_API_BASE_URL: "https://api.e2e.test",
      NEXT_PUBLIC_SITE_URL: "https://e2e.test",
      NEXT_PUBLIC_MCP_URL: "https://mcp.e2e.test/mcp",
    },
  },
  projects: [
    ...DEVICES.flatMap(({ name, grepInvert, use }) => [
      { name, grepInvert: [grepInvert, LANDING], use },
      // The landing page's rows and interactions in their own projects, two workers each (v1-67): the hero's globe
      // draws on the CPU in headless Chromium, and more parallel globe pages than that starve each other of frames.
      { name: `${name}-landing`, grep: LANDING, grepInvert, workers: 2, use },
    ]),
  ],
});
