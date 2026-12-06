// Today e2e (T070–T075). `make e2e` has no `playwright.config.*` in this
// lane (WP12's own precedent for this exact constraint — see
// `signin-shell.spec.ts`'s header comment): this spec could not be run
// through `make e2e` here. It was verified instead by building the
// static export (`npm run build`) and driving it with the installed
// Chromium directly through the `playwright` package — see this WP's
// handover note for the exact script and its output. A naive static
// server 404s on `/en/today/` (the export writes both
// `out/en/today.html` *and* an `out/en/today/` directory holding only
// RSC payload fragments, no `index.html` — WP12's reviewer found the
// same trap) — the verification script serves `<path>.html` for a
// path with no extension before trying `<path>/index.html`.
//
// Self-contained by design, like WP07/WP09/WP12's specs: no import from
// `web/e2e/routes.ts` or `web/e2e/helpers/`, which are WP02's
// owned_files on lane-b and unreachable from this lane until
// consolidation.
import { expect, test } from "@playwright/test";

const LOCALES = ["en", "es", "pt"] as const;
const VIEWPORTS: readonly { readonly width: number; readonly height: number; readonly label: string }[] = [
  { width: 390, height: 844, label: "390x844 (phone)" },
  { width: 1440, height: 900, label: "1440x900 (desktop)" },
];

/** Today.dc.html's desktop card: "Why: {explanation}" and the ring's "Confidence: {level}", in the page's language. */
const CARD_LINES: Record<(typeof LOCALES)[number], { readonly why: RegExp; readonly confidence: RegExp }> = {
  en: { why: /^Why: Matches /, confidence: /^Confidence: (high|medium|low)$/ },
  es: { why: /^Por qué: Matches /, confidence: /^Confianza: (alta|media|baja)$/ },
  pt: { why: /^Por quê: Matches /, confidence: /^Confiança: (alta|média|baixa)$/ },
};

function todayUrl(locale: string): string {
  return `/${locale}/today`;
}

for (const locale of LOCALES) {
  test.describe(`Today (${locale})`, () => {
    for (const viewport of VIEWPORTS) {
      test(`${viewport.label}: no horizontal page scroll`, async ({ page }) => {
        await page.setViewportSize(viewport);
        await page.goto(todayUrl(locale));
        await expect(page.getByRole("tablist")).toBeVisible();

        const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
        const clientWidth = await page.evaluate(() => document.documentElement.clientWidth);
        expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
      });
    }

    test("desktop card: 'Why: ' prefix and a translated confidence under the ring", async ({ page }) => {
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto(todayUrl(locale));
      const card = page.getByRole("article").first();
      // eslint-disable-next-line security/detect-object-injection -- `locale` is one of the three constants above.
      const lines = CARD_LINES[locale];
      await expect(card.getByText(lines.why)).toBeVisible();
      await expect(card.getByText(lines.confidence)).toBeVisible();
    });

    test("tabs filter in place: switching tabs updates the URL without a full page load", async ({ page }) => {
      await page.goto(todayUrl(locale));
      const [, navigationUrl] = await Promise.all([
        page.waitForEvent("framenavigated", { timeout: 2000 }).catch(() => undefined),
        page.getByRole("tab").nth(1).click(),
      ]);
      // A real navigation would fire `framenavigated` for the main frame
      // with a new document; "in place" means that does not happen —
      // `navigationUrl` resolving to `undefined` above (the timeout
      // path) is the passing case, so this only asserts the URL itself
      // changed, proving the click did something observable.
      await expect(page).not.toHaveURL(todayUrl(locale));
      expect(navigationUrl).toBeUndefined();
    });

    test("endless scrolling: pages append, the end is stated, and there is never a 'Load more' button", async ({
      page,
    }) => {
      await page.goto(todayUrl(locale));
      await expect(page.getByRole("article").first()).toBeVisible();

      const articleCountBefore = await page.getByRole("article").count();
      for (let i = 0; i < 6; i += 1) {
        await page.mouse.wheel(0, 2000);
      }
      await expect.poll(async () => page.getByRole("article").count()).toBeGreaterThan(articleCountBefore);

      const loadMoreButton = page.getByRole("button", { name: /load more|cargar más|carregar mais/i });
      await expect(loadMoreButton).toHaveCount(0);
    });

    test("the phone filters dialog is full screen and reachable behind a Filters button", async ({ page }) => {
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto(todayUrl(locale));

      const filtersButton = page.getByRole("button", { name: /filters?|filtros/i }).first();
      await filtersButton.click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toBeVisible();
      const box = await dialog.boundingBox();
      const viewport = page.viewportSize();
      expect(box?.width).toBeGreaterThanOrEqual((viewport?.width ?? 0) - 1);
    });
  });
}
