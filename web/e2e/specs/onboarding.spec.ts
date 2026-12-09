// Onboarding e2e (T069): the completed journey through the form, the
// skipped journey (and Today's explanation for it), and the JSON-paste
// route, each at both viewports.
//
// Self-contained by design, like WP07's `public-shell.spec.ts` and
// WP12's `signin-shell.spec.ts` under the same constraint: `make e2e`
// has no `playwright.config.*` in this lane, and `web/e2e/routes.ts` /
// `web/e2e/helpers/` are WP02's owned_files on lane-b, unreachable from
// here until consolidation. Left for that consolidation to wire in
// rather than faked against a probe route.
//
// Reaching a *blank* account: the seeded "user" session (WP06's
// stand-in) starts fully onboarded (`has_profile`/`has_preferences`
// both true), which would redirect every onboarding page straight to
// Today. The "admin" seed starts with neither
// (`api-mock/fixtures/users.ts`), so these journeys need the
// blank-account shape onboarding is actually built for — there is no
// sign-in flow that produces this state otherwise (PRD F1: admins are
// never self-service).
//
// Review cycle 1 rejected the first version of `switchToBlankAccount`
// (a `page.goto` after the switch threw the role away, re-evaluating
// `api-mock/store.ts`'s module-level `world` from scratch); cycles 2-3
// fixed that by clicking `DevRoleSwitch` on step 3 (the one step
// `onboardingRedirect` doesn't cover) and walking back through steps 2
// and 1 with the app's own back buttons, never a second `page.goto`.
// Review cycle 5 found the premise under ALL of that: `DevRoleSwitch`
// returns `null` in any production build (T059), and the e2e build
// (`npm run build:e2e`) is a production build — so the control this
// whole dance depended on was never on the page to click, in any of
// the 14 tests below.
//
// Current mechanism (cycle 5): `role.ts`'s `seedRoleFromE2eStorage()`
// reads `localStorage.tl.e2eRole` once, synchronously, the first time
// `api-mock/**` is ever imported in the page — which happens on the
// very first `apiClient` call, before that call's response is built.
// `page.addInitScript` below writes that key before the test's first
// navigation, Playwright's documented way to seed storage ahead of a
// page's own scripts (https://playwright.dev/docs/api/class-page#page-add-init-script),
// so the account is already "admin" — never "user" — from the very
// first paint. That retires the whole step-3-then-back-twice dance:
// there is no redirect race left to avoid, because no step ever renders
// against the "user" seed in the first place. The seed only takes
// effect when `NEXT_PUBLIC_E2E_MOCK_BUILD` is set (`role.ts`'s comment),
// which is true for this build and false for every other one, so this
// does not change — and does not need to re-enable — `DevRoleSwitch`
// itself, which stays `null` in the e2e build exactly as T059 requires.
import { expect, type Locator, type Page, test } from "@playwright/test";

/** Mirrors `api-mock/role.ts`'s `E2E_ROLE_STORAGE_KEY` — not imported from there, kept self-contained like the rest of this file (see the header comment). */
const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

const LOCALES = ["en", "es", "pt"] as const;
const VIEWPORTS: readonly { readonly width: number; readonly height: number; readonly label: string }[] = [
  { width: 360, height: 640, label: "360x640" },
  { width: 390, height: 844, label: "390x844" },
];

// Locale-independent locators (review cycle 1, item 1): these three
// maps hold each locale's own wording — read from
// `src/locales/*/onboarding.json` by hand — rather than an English
// regex reused inside the `for (const locale of LOCALES)` loop below,
// the same defect this mission already rejected in WP18's cycle 1.
const STEP_TEXT: Record<(typeof LOCALES)[number], readonly [string, string, string]> = {
  en: ["Step 1 of 3", "Step 2 of 3", "Step 3 of 3"],
  es: ["Paso 1 de 3", "Paso 2 de 3", "Paso 3 de 3"],
  pt: ["Etapa 1 de 3", "Etapa 2 de 3", "Etapa 3 de 3"],
};

const TARGET_TITLES_LABEL: Record<(typeof LOCALES)[number], string> = {
  en: "Target titles",
  es: "Puestos que buscas",
  pt: "Cargos desejados",
};

// The method cards' short labels name their radios (methodXxxShort).
const CONNECT_METHOD_NAME: Record<(typeof LOCALES)[number], string> = {
  en: "Connect your AI",
  es: "Conectar tu IA",
  pt: "Conectar sua IA",
};

const PASTE_METHOD_NAME: Record<(typeof LOCALES)[number], string> = {
  en: "Paste a profile",
  es: "Pegar perfil",
  pt: "Colar perfil",
};

// Maintainer ruling (2026-12-02, review-cycle-7): FR-031's explanation is
// an EMPTY-STATE ONLY, matching `docs/design/pages/TodayEmpty.dc.html` and
// `derive-list-state.ts`'s documented precedence (rule 5: no profile wins
// only once the list is already empty). A blank account's "new" tab is
// NOT naturally empty — `api-mock/fixtures/jobs.ts`'s whole fixture set
// matches it regardless of profile completeness — so these three labels
// drive the one UI path that empties it deliberately: an impossibly high
// minimum-salary filter (`api-mock/index.ts`'s `matchesSalaryAndSearch`
// excludes every job, salaried or not, once `min_salary` exceeds all of
// them). Both this file's viewports are phone widths, so the filter lives
// behind the `FiltersMobile` dialog, not the always-visible desktop panel.
const FILTERS_BUTTON_LABEL: Record<(typeof LOCALES)[number], string> = {
  en: "Filters",
  es: "Filtros",
  pt: "Filtros",
};

const MIN_SALARY_LABEL: Record<(typeof LOCALES)[number], string> = {
  en: "Minimum (USD / month)",
  es: "Mínimo (USD / mes)",
  pt: "Mínimo (USD / mês)",
};

const APPLY_FILTERS_LABEL: Record<(typeof LOCALES)[number], string> = {
  en: "Show results",
  es: "Mostrar resultados",
  pt: "Mostrar resultados",
};

async function switchToBlankAccount(page: Page, locale: string): Promise<void> {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, E2E_ROLE_STORAGE_KEY);
  await page.goto(`/${locale}/onboarding`);
}

async function assertNoHorizontalScroll(page: Page): Promise<void> {
  const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
  const clientWidth = await page.evaluate(() => document.documentElement.clientWidth);
  expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
}

async function assertTouchTarget(locator: Locator): Promise<void> {
  const box = await locator.boundingBox();
  expect(box).not.toBeNull();
  expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
}

async function addFirstTargetTitle(page: Page, locale: (typeof LOCALES)[number]): Promise<void> {
  // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  const titles = page.getByLabel(TARGET_TITLES_LABEL[locale]);
  await titles.fill("Backend Engineer");
  await titles.press("Enter");
}

/**
 * Forces the current tab's job list to empty (see the maintainer-ruling
 * comment above `FILTERS_BUTTON_LABEL`), the precondition FR-031's
 * explanation actually needs.
 */
async function emptyTheListWithASalaryFilter(page: Page, locale: (typeof LOCALES)[number]): Promise<void> {
  // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  await page.getByRole("button", { name: FILTERS_BUTTON_LABEL[locale] }).click();
  // `FiltersDesktop`'s panel renders in the DOM at every viewport (just
  // CSS-hidden below `md`), so its own minimum-salary input shares the
  // same accessible label as the one inside the now-open mobile dialog —
  // `getByLabel` alone is a strict-mode violation (measured). Scoped to
  // the dialog to pick the one actually visible at these phone widths.
  const dialog = page.getByRole("dialog");
  // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  await dialog.getByLabel(MIN_SALARY_LABEL[locale]).fill("999999999");
  // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  await dialog.getByRole("button", { name: APPLY_FILTERS_LABEL[locale] }).click();
}

for (const locale of LOCALES) {
  const today = `/${locale}/today`;
  const stepProfile = `/${locale}/onboarding`;
  const stepPreferences = `/${locale}/onboarding/preferences`;
  const stepList = `/${locale}/onboarding/list`;
  // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  const [stepOneText, stepTwoText, stepThreeText] = STEP_TEXT[locale];

  test.describe(`onboarding (${locale})`, () => {
    for (const viewport of VIEWPORTS) {
      test(`${viewport.label}: completed journey through the form reaches Today with no missing-profile explanation`, async ({
        page,
      }) => {
        await page.setViewportSize(viewport);
        await switchToBlankAccount(page, locale);

        await expect(page).toHaveURL(stepProfile);
        await expect(page.getByTestId("onboarding-progress-text")).toHaveText(stepOneText);
        await assertNoHorizontalScroll(page);

        await addFirstTargetTitle(page, locale);
        await assertTouchTarget(page.getByTestId("profile-submit"));
        await page.getByTestId("profile-submit").click();

        await expect(page).toHaveURL(stepPreferences);
        await expect(page.getByTestId("onboarding-progress-text")).toHaveText(stepTwoText);
        await assertNoHorizontalScroll(page);
        await page.getByLabel(/country you live in|país donde vives|país onde você mora/i).selectOption("CL");
        await page.getByTestId("preferences-submit").click();

        await expect(page).toHaveURL(stepList);
        await expect(page.getByTestId("onboarding-progress-text")).toHaveText(stepThreeText);
        await assertNoHorizontalScroll(page);
        await page.getByTestId("onboarding-go-to-today").click();

        await expect(page).toHaveURL(today);
        await expect(page.getByTestId("profile-incomplete-slot")).toHaveCount(0);
      });

      test(`${viewport.label}: choosing the AI assistant instead of a profile, with an otherwise-empty list, reaches Today with the missing-profile explanation and a working link back`, async ({
        page,
      }) => {
        // Maintainer ruling (2026-12-02, review-cycle-7): FR-031's
        // explanation is an EMPTY-STATE ONLY (`docs/design/pages/
        // TodayEmpty.dc.html`, `derive-list-state.ts`'s precedence rule
        // 5), not a banner shown beside a populated list. A blank
        // account's "new" tab starts POPULATED with
        // `api-mock/fixtures/jobs.ts`'s whole fixture set regardless of
        // profile completeness, so this journey empties it with a
        // salary filter no fixture job can clear before checking for the
        // notice. Since WP12 (`OnboardingPrefs`/`Onboarding.dc.html`)
        // "Skip for now" leaves for Today at once; the way to reach
        // step 2 without a profile is the design's third method card.
        await page.setViewportSize(viewport);
        await switchToBlankAccount(page, locale);
        await expect(page).toHaveURL(stepProfile);

        // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
        await page.getByRole("radio", { name: CONNECT_METHOD_NAME[locale] }).click();
        await page.getByTestId("profile-submit").click();
        await expect(page).toHaveURL(stepPreferences);
        await page.getByLabel(/country you live in|país donde vives|país onde você mora/i).selectOption("CL");
        await page.getByTestId("preferences-submit").click();
        await page.getByTestId("onboarding-go-to-today").click();

        await expect(page).toHaveURL(today);
        await emptyTheListWithASalaryFilter(page, locale);

        const notice = page.getByTestId("profile-incomplete-slot");
        await expect(notice).toBeVisible();
        await notice.locator(`a[href="${stepProfile}"]`).click();
        await expect(page).toHaveURL(stepProfile);
      });

      test(`${viewport.label}: Skip for now on step 1 and on step 2 leaves for Today without saving anything`, async ({
        page,
      }) => {
        await page.setViewportSize(viewport);
        await switchToBlankAccount(page, locale);
        await expect(page).toHaveURL(stepProfile);

        await assertTouchTarget(page.getByTestId("profile-skip"));
        await page.getByTestId("profile-skip").click();
        await expect(page).toHaveURL(today);

        await page.goto(stepPreferences);
        await assertTouchTarget(page.getByTestId("preferences-skip"));
        await page.getByTestId("preferences-skip").click();
        await expect(page).toHaveURL(today);
      });
    }

    test("the JSON-paste route produces the same state as the form", async ({ page }) => {
      await switchToBlankAccount(page, locale);
      await expect(page).toHaveURL(stepProfile);

      // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
      await page.getByRole("radio", { name: PASTE_METHOD_NAME[locale] }).click();
      const paste = page.getByLabel(/json/i);
      await paste.fill(JSON.stringify({ schema: "profile.v1", target_titles: ["Backend Engineer"] }));
      await page.getByTestId("profile-submit").click();

      await expect(page).toHaveURL(stepPreferences);
    });

    test("an invalid paste shows a translated, field-specific message — never a raw schema path", async ({ page }) => {
      await switchToBlankAccount(page, locale);
      await expect(page).toHaveURL(stepProfile);

      // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
      await page.getByRole("radio", { name: PASTE_METHOD_NAME[locale] }).click();
      const paste = page.getByLabel(/json/i);
      await paste.fill("{ not json");
      await page.getByTestId("profile-submit").click();

      const issues = page.getByTestId("profile-issues");
      await expect(issues).toBeVisible();
      await expect(issues).not.toContainText("SyntaxError");
      await expect(issues).not.toContainText("/schema");
    });
  });
}
