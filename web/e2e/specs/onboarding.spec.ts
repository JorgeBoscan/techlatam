// Onboarding e2e (T069, v0-36): the completed journey through the form, the connect path (the assistant's
// `set_profile` simulated by the stand-in), the required fields of steps 1 and 2, and the JSON-paste route with its
// refusal, each at both viewports. There is no skipped journey since v0-36: no "Skip for now" on step 1 or 2.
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
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { expect, type Locator, type Page, test } from "@playwright/test";

/** Mirrors `api-mock/role.ts`'s `E2E_ROLE_STORAGE_KEY` — not imported from there, kept self-contained like the rest of this file (see the header comment). */
const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

const LOCALES = ["en", "es", "pt"] as const;

/** The profile prompt in a locale: the shared body plus its ending, read from the files the Go server embeds (v0-37). */
function promptText(locale: (typeof LOCALES)[number], ending: "mcp_end" | "paste_end"): string {
  const part = (name: string): string =>
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- fixed file names in internal/mcpserver, never input
    readFileSync(
      resolve(
        dirname(fileURLToPath(import.meta.url)),
        "../../../internal/mcpserver",
        `profile_prompt_${name}.${locale}.txt`,
      ),
      "utf8",
    ).trim();
  return `${part("body")} ${part(ending)}`;
}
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

const SKILLS_LABEL: Record<(typeof LOCALES)[number], string> = { en: "Skills", es: "Habilidades", pt: "Habilidades" };
const LANGUAGES_LABEL: Record<(typeof LOCALES)[number], string> = { en: "Languages", es: "Idiomas", pt: "Idiomas" };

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

/** Step 1's required fields (v0-36): a title, a skill and a language; "español nativo" matches in every locale. */
async function fillStepOne(page: Page, locale: (typeof LOCALES)[number]): Promise<void> {
  await addFirstTargetTitle(page, locale);
  // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  const skills = page.getByLabel(SKILLS_LABEL[locale]);
  await skills.fill("Go");
  await skills.press("Enter");
  // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  const languages = page.getByRole("combobox", { name: LANGUAGES_LABEL[locale] });
  await languages.fill("español nativo");
  await languages.press("Enter");
}

/** Step 2's required fields: the country, and Remote (the first work mode). */
async function fillStepTwo(page: Page): Promise<void> {
  await page.getByLabel(/country you live in|país donde vives|país onde você mora/i).selectOption("CL");
  await page.getByRole("checkbox", { name: /^(remote|remoto)$/i }).check();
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

        await fillStepOne(page, locale);
        await assertTouchTarget(page.getByTestId("profile-submit"));
        await page.getByTestId("profile-submit").click();

        await expect(page).toHaveURL(stepPreferences);
        await expect(page.getByTestId("onboarding-progress-text")).toHaveText(stepTwoText);
        await assertNoHorizontalScroll(page);
        await fillStepTwo(page);
        await page.getByTestId("preferences-submit").click();

        await expect(page).toHaveURL(stepList);
        await expect(page.getByTestId("onboarding-progress-text")).toHaveText(stepThreeText);
        await assertNoHorizontalScroll(page);
        await page.getByTestId("onboarding-go-to-today").click();

        await expect(page).toHaveURL(today);
        await expect(page.getByTestId("profile-incomplete-slot")).toHaveCount(0);
      });

      test(`${viewport.label}: connect path: the panel, the refusal with no profile, then the list once the assistant has sent one`, async ({
        page,
      }) => {
        await page.setViewportSize(viewport);
        await switchToBlankAccount(page, locale);
        await expect(page).toHaveURL(stepProfile);

        // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
        await page.getByRole("radio", { name: CONNECT_METHOD_NAME[locale] }).click();
        await expect(page).toHaveURL(/\?method=connect$/);
        const panel = page.getByTestId("connect-panel");
        await expect(panel).toBeVisible();
        await expect(panel.getByRole("heading", { level: 3 })).toHaveCount(3);
        await expect(panel.locator('a[href$="/connect"]')).toHaveCount(0);
        // The prompt is in the page's language and names set_profile, the same text in every language (v0-37).
        await expect(page.getByTestId("prompt-box-text")).toHaveText(promptText(locale, "mcp_end"));
        await expect(page.getByTestId("prompt-box-text")).toContainText("set_profile");
        await assertNoHorizontalScroll(page);

        // The assistant has sent nothing yet: Continue stays, says so, and focuses the panel's first control.
        await page.getByTestId("profile-submit").click();
        await expect(page).toHaveURL(/\?method=connect$/);
        const alert = panel.locator("xpath=following-sibling::p[@role='alert']");
        await expect(alert).toBeVisible();
        await expect(panel).toHaveAttribute("aria-invalid", "true");
        await expect(page.getByTestId("token-name")).toBeFocused();

        // The assistant calls set_profile: the stand-in gives the account a complete profile, source mcp.
        await page.evaluate(() => {
          window.localStorage.setItem("tl.e2eSetProfile", "1");
        });
        await page.getByTestId("profile-submit").click();
        await expect(page).toHaveURL(stepList);
        await assertNoHorizontalScroll(page);
      });

      test(`${viewport.label}: step 1 and step 2 name every required field left empty, and neither has Skip for now`, async ({
        page,
      }) => {
        await page.setViewportSize(viewport);
        await switchToBlankAccount(page, locale);
        await expect(page).toHaveURL(stepProfile);
        await expect(page.getByTestId("profile-skip")).toHaveCount(0);

        await expect(page.getByRole("main").getByRole("alert")).toHaveCount(0);
        await page.getByTestId("profile-submit").click();
        await expect(page.getByRole("main").getByRole("alert")).toHaveCount(3);
        await expect(page.locator("[aria-invalid=true]").first()).toBeFocused();
        await expect(page).toHaveURL(stepProfile);
        await assertNoHorizontalScroll(page);

        await fillStepOne(page, locale);
        await page.getByTestId("profile-submit").click();
        await expect(page).toHaveURL(stepPreferences);
        await expect(page.getByTestId("preferences-skip")).toHaveCount(0);

        await page.getByTestId("preferences-submit").click();
        await expect(page.getByRole("main").getByRole("alert")).toHaveCount(2);
        await expect(page).toHaveURL(stepPreferences);
        await assertNoHorizontalScroll(page);
        await fillStepTwo(page);
        await page.getByTestId("preferences-submit").click();
        await expect(page).toHaveURL(stepList);
      });
    }

    test("the JSON-paste route produces the same state as the form", async ({ page }) => {
      await switchToBlankAccount(page, locale);
      await expect(page).toHaveURL(stepProfile);

      // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
      await page.getByRole("radio", { name: PASTE_METHOD_NAME[locale] }).click();
      await expect(page.getByTestId("prompt-box-text")).toHaveText(promptText(locale, "paste_end"));
      const paste = page.getByLabel(/json/i);
      await paste.fill(
        JSON.stringify({
          schema: "profile.v1",
          target_titles: ["Backend Engineer"],
          skills: [{ name: "Go" }],
          languages: [{ code: "es", level: "native" }],
          location: { country: "CL" },
          work_modes: ["remote"],
        }),
      );
      await page.getByTestId("profile-submit").click();

      // A complete paste leaves nothing for step 2, so the path guard lands on the list.
      await expect(page).toHaveURL(stepList);
    });

    test("a paste that leaves the country and work modes out is refused, naming them", async ({ page }) => {
      await switchToBlankAccount(page, locale);
      await expect(page).toHaveURL(stepProfile);

      // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
      await page.getByRole("radio", { name: PASTE_METHOD_NAME[locale] }).click();
      await page.getByLabel(/json/i).fill(
        JSON.stringify({
          schema: "profile.v1",
          target_titles: ["Backend Engineer"],
          skills: [{ name: "Go" }],
          languages: [{ code: "es", level: "native" }],
        }),
      );
      await page.getByTestId("profile-submit").click();

      const issues = page.getByTestId("profile-issues");
      await expect(issues).toBeVisible();
      await expect(issues).toContainText("location.country");
      await expect(issues).toContainText("work_modes");
      await expect(page).toHaveURL(/\/onboarding(\?method=paste)?$/);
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
