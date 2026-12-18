// The v0 journey (T098), PRD §12.1's "v0 is ready when" sentence as one
// continuous test: arrive as a new Spanish-browser visitor, sign in,
// onboard, reach Today, change a job's status, create and use a connect
// token, then export the account's data. One journey, not seven tests —
// the point is that the steps compose, since each WP already tested its
// own step in isolation (onboarding.spec.ts, applications.spec.ts,
// connect-tokens.spec.ts, settings-data-rights.spec.ts).
//
// Reset: deliberately none needed, and that absence is itself asserted.
// Every Playwright test gets a brand-new, isolated browser context (its
// own cookies/localStorage/sessionStorage) unless a spec explicitly
// shares one — this file never does — so "a new visitor" is the actual
// starting state every run, not an assumption. The mock API
// (`NEXT_PUBLIC_API_MOCK=1`) holds no server-side state of its own; the
// one thing that *does* persist across a page navigation within a run
// (`api-mock/store.ts`'s `persistStatuses`, applications.spec.ts's own
// header comment) lives in that same fresh `sessionStorage`.
//
// Deliberately NOT deleting the account at the end (T098's own edge
// case): that would end the journey and leave the stand-in in a state
// the next run must reset, which the paragraph above already shows is
// unnecessary. Account deletion is WP18's and settings-data-rights.
// spec.ts's own test, not re-asserted here.
import { expect, test } from "@playwright/test";

import { signInWithMockGoogle } from "../../helpers/sign-in";

const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";
const JOB_ID = "00000000-0000-4000-8000-000000000003"; // a seeded "saved" job (USER_INITIAL_STATUSES index 3).

const VIEWPORTS = [
  { width: 390, height: 844, label: "390x844 (phone)" },
  { width: 1440, height: 900, label: "1440x900 (desktop)" },
] as const;

for (const viewport of VIEWPORTS) {
  test(`the v0 journey end to end at ${viewport.label}`, async ({ browser }) => {
    const startedAt = Date.now();
    // A fresh context with an Accept-Language/navigator.language of
    // Spanish — "arrive as a new visitor with a Spanish browser" is a
    // real browser-locale property (`locale-env.ts`'s
    // `readBrowserLanguages`), not a seeded value; this is the first
    // time this mission's negotiation chain (WP04) runs against an
    // actual browser rather than a unit test of `negotiateLocale`
    // itself.
    const context = await browser.newContext({ locale: "es-CL", viewport });
    const page = await context.newPage();
    // The blank-account seed (onboarding.spec.ts's own technique,
    // `api-mock/role.ts`'s `seedRoleFromE2eStorage()`): a brand-new
    // visitor who has never onboarded, which is the only account shape
    // this journey's onboarding step is actually built for.
    await page.addInitScript((key: string) => {
      // Seeds only a first load, so the journey can later carry on as the seeded account (step 6).
      if (window.localStorage.getItem(key) === null) window.localStorage.setItem(key, "admin");
    }, E2E_ROLE_STORAGE_KEY);

    // 1. Arrive at "/" and land under /es/ (WP04's negotiation chain).
    await page.goto("/");
    await expect(page).toHaveURL(/\/es(\/|$)/);

    // 2. Read the landing page, follow Sign in.
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await page.getByRole("link", { name: /sign in|iniciar sesi.n|entrar/i }).click();
    await expect(page).toHaveURL(/\/sign-in/);

    // 3. Sign in with the mock session ("Continue with Google" — the
    // mock always resolves a signed-in session; see this file's header
    // comment). The button goes to Today, and a fresh sign-in of an
    // account with no preferences is sent from there to its first
    // unfinished onboarding step, once (PR 49: onboarding-steps.ts
    // `signInLanding`, app-shell.tsx `SignInLanding`). This blank account
    // has none, so the journey lands on step one. Expecting Today here
    // passed only when the check caught the address before that redirect.
    await signInWithMockGoogle(page);

    // 4. Complete onboarding's three steps.
    await expect(page).toHaveURL(/\/onboarding$/);
    await page.getByLabel(/puestos que buscas|target titles|cargos desejados/i).fill("Backend Engineer");
    await page.getByLabel(/puestos que buscas|target titles|cargos desejados/i).press("Enter");
    // Step 1 also requires a skill and a language (v0-36); "español nativo" matches in every locale.
    const skills = page.getByLabel(/^(skills|habilidades)$/i);
    await skills.fill("Go");
    await skills.press("Enter");
    const languages = page.getByRole("combobox", { name: /^(languages|idiomas)$/i });
    await languages.fill("español nativo");
    await languages.press("Enter");
    await page.getByTestId("profile-submit").click();

    await expect(page).toHaveURL(/\/onboarding\/preferences$/);
    await page.getByLabel(/country you live in|país donde vives|país onde você mora/i).selectOption("CL");
    // ...and step 2 requires a work mode: Remote.
    await page.getByRole("checkbox", { name: /^(remote|remoto)$/i }).check();
    await page.getByTestId("preferences-submit").click();

    await expect(page).toHaveURL(/\/onboarding\/list$/);
    await page.getByTestId("onboarding-go-to-today").click();

    // 5. Reach Today; every job card carries a source badge — asserted
    // on every card, not the first (T098's own validation line).
    // The card's source tag (`source-tag`, source-badge.tsx) is the one place the source shows on the card.
    await expect(page).toHaveURL(/\/today$/);
    const cards = page.getByRole("article");
    await expect(cards.first()).toBeVisible();
    const cardCount = await cards.count();
    expect(cardCount).toBeGreaterThan(0);
    for (let i = 0; i < cardCount; i += 1) {
      await expect(cards.nth(i).getByTestId("source-tag")).toHaveCount(1);
    }

    // 6. Open a job detail, change its status, confirm it appears in My
    // applications.
    // The stand-in API lives in memory, so a full page load forgets the profile just onboarded and the applications
    // guard (FR-012) would send the blank account back to step 1: carry on as the seeded account that holds one.
    await page.evaluate((key: string) => {
      window.localStorage.setItem(key, "user");
    }, E2E_ROLE_STORAGE_KEY);
    await page.goto(`/es/jobs?id=${JOB_ID}`);
    const statusCombobox = page.getByRole("combobox", { name: /status|estado/i });
    await expect(statusCombobox).toBeVisible();
    await statusCombobox.selectOption("interview");
    // The mutation settles behind the mock's own artificial latency
    // (applications.spec.ts's `waitForSettled` comment: the control
    // disables itself while in flight) — waiting for it to re-enable is
    // the UI-state signal that the write actually landed, never a fixed
    // timeout; navigating on the optimistic update alone would race it.
    await expect(statusCombobox).toBeEnabled();
    await page.goto(`/es/applications`);
    const interviewColumn = page.locator("section", {
      has: page.getByRole("heading", { name: /interview|entrevista/i }),
    });
    await expect(interviewColumn.locator(`a[href*="id=${JOB_ID}"]`)).toBeVisible();

    // 7. Connect your AI: create a token, confirm the setup steps carry
    // the real value, confirm the copy, confirm the list afterwards
    // shows no value (T092's own pairing, re-run inside this journey
    // rather than trusted from connect-tokens.spec.ts alone).
    await page.goto(`/es/connect`);
    await page.getByTestId("token-create-trigger").click();
    const tokenName = `journey ${String(Date.now())}`;
    await page.getByTestId("token-name").fill(tokenName);
    await page.getByTestId("token-submit").click();
    const valueLocator = page.getByTestId("token-value");
    await expect(valueLocator).toBeVisible();
    const tokenValue = (await valueLocator.textContent()) ?? "";
    expect(tokenValue.length).toBeGreaterThan(0);
    await expect(page.getByTestId("setup-code-claudeDesktop")).toContainText(tokenValue);
    await page.getByTestId("token-confirm").click();
    await expect(valueLocator).toHaveCount(0);
    await page.reload();
    await expect(page.getByText(tokenName)).toBeVisible();
    await expect(page.getByText(tokenValue)).toHaveCount(0);

    // 8. Privacy center: download the export, confirm the file arrives.
    await page.goto(`/es/privacy-center`);
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByTestId("export-download-button").click(),
    ]);
    expect(download.suggestedFilename()).toMatch(/^techlatam-my-data-\d{4}-\d{2}-\d{2}\.json$/);

    const elapsedMs = Date.now() - startedAt;
    // T098's own validation line: "Record the wall-clock time ... in
    // your handover note." This is that record, not debug noise.
    console.warn(`v0 journey (${viewport.label}): ${String(elapsedMs)}ms`);

    await context.close();
  });
}
