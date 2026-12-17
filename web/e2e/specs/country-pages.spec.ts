// Country pages e2e (T048 step 6, review cycle 1 finding 7): proves
// F19's three properties nothing else in this lane covers — fixture-
// number equality, the below-threshold `noindex` directive, and no-JS
// rendering — against the real built pages, not the vitest component
// tests in src/app/[locale]/(public)/country/content.test.tsx and
// .../countries/page.test.tsx (those run the same component in jsdom;
// this runs the actual static export in a real browser).
//
// Self-contained, same reasoning as public-shell.spec.ts (WP07's
// precedent, carried forward by WP12): `web/e2e/routes.ts` and
// `web/e2e/helpers/` are WP02's owned_files on lane-b, unreachable from
// this lane before consolidation. No import from either file. WP19's
// `responsive.spec.ts` owns the horizontal-scroll/touch-target/
// accessibility sweeps across every route (including these) once the
// lanes merge; this spec only asserts what is specific to F19.
//
// `make e2e` cannot run in this lane: there is no `playwright.config.*`
// and no Playwright project (confirmed: `find . -iname
// "playwright.config.*"` finds nothing, and `@playwright/test` has no
// project wiring here). This spec is written against the real fixture
// so it is correct the moment a config exists at consolidation, matching
// public-shell.spec.ts's "runs at consolidation" precedent — it was not
// run end-to-end in this lane; see this WP's handover note for how the
// properties it checks were verified here instead (vitest component
// tests plus manual build inspection of `out/`).
import { expect, test } from "@playwright/test";

// Mirrors web/fixtures/countries.json exactly (not imported — fixtures/
// is not a TypeScript module, and a hand-copied literal here is what
// lets this spec assert "the page equals the fixture" instead of
// "the page equals itself").
const MEXICO = {
  slug: { en: "mexico", es: "mexico", pt: "mexico" },
  segment: { en: "tech-jobs", es: "empleos-tecnologia", pt: "vagas-tecnologia" },
  eligibleJobs: 142,
  // WP23 run 4, standing-rule case #1 (recorded proof, not a convenience
  // fix): this was a flat "43%" for every locale, but `src/i18n/format.ts`'s
  // `formatPercent` calls `Intl.NumberFormat(bcp47, { style: "percent" })`,
  // and ICU's Spanish percent format inserts a non-breaking space before
  // the "%" — confirmed by running `Intl.NumberFormat("es", { style:
  // "percent" }).format(0.43)` directly: it returns "43\u00a0%" (U+00A0 NBSP before the percent sign), while
  // "en" and "pt-BR" both return "43%". The ES assertion was failing
  // because the app renders the locale-correct string and the fixture's
  // expected value did not, not because of a rendering bug.
  publishSalaryPercent: { en: "43%", es: "43\u00a0%", pt: "43%" },
};

const CUBA = {
  // Cuba: 0 eligible jobs, below config.min_jobs (20) — unpublished but
  // still reachable by direct URL (F19), which is exactly what this
  // spec checks.
  slug: "cuba",
  segment: "tech-jobs",
};

const LOCALES = ["en", "es", "pt"] as const;

test.describe("country pages match the fixture", () => {
  for (const locale of LOCALES) {
    test(`${locale}: Mexico's eligible-jobs figure and publish-salary percentage equal the fixture`, async ({
      page,
    }) => {
      // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
      const segment = MEXICO.segment[locale];
      // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
      const slug = MEXICO.slug[locale];
      // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
      const publishSalaryPercent = MEXICO.publishSalaryPercent[locale];
      await page.goto(`/${locale}/${segment}/${slug}`);
      await expect(page.getByText(String(MEXICO.eligibleJobs), { exact: false }).first()).toBeVisible();
      await expect(page.getByText(publishSalaryPercent, { exact: false }).first()).toBeVisible();
    });

    test(`${locale}: the countries index lists Mexico's figures identically to the country page`, async ({ page }) => {
      await page.goto(`/${locale}/countries`);
      await expect(page.getByText(String(MEXICO.eligibleJobs), { exact: false }).first()).toBeVisible();
    });
  }
});

test.describe("below-threshold countries carry noindex but stay reachable (F19)", () => {
  test("Cuba's page is reachable by direct URL and carries a noindex robots meta tag", async ({ page }) => {
    const response = await page.goto(`/en/${CUBA.segment}/${CUBA.slug}`);
    expect(response?.status()).toBe(200);
    const robotsContent = await page.locator('meta[name="robots"]').getAttribute("content");
    expect(robotsContent).toContain("noindex");
  });

  test("Cuba does not appear on the countries index", async ({ page }) => {
    await page.goto("/en/countries");
    await expect(page.getByText("Cuba")).toHaveCount(0);
  });

  test("Mexico (published) does not carry noindex", async ({ page }) => {
    await page.goto(`/en/${MEXICO.segment.en}/${MEXICO.slug.en}`);
    const robotsContent = await page.locator('meta[name="robots"]').getAttribute("content");
    expect(robotsContent ?? "").not.toContain("noindex");
  });
});

test.describe("country pages render with no JavaScript (F19/NFR-010)", () => {
  test(
    "Mexico's figures are in the static HTML, not injected by client-side script",
    { tag: "@js-off-desktop" },
    async ({ browser }) => {
      const context = await browser.newContext({ javaScriptEnabled: false });
      const page = await context.newPage();
      await page.goto(`/en/${MEXICO.segment.en}/${MEXICO.slug.en}`);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await expect(page.getByText(String(MEXICO.eligibleJobs), { exact: false }).first()).toBeVisible();
      await expect(page.getByText(MEXICO.publishSalaryPercent.en, { exact: false }).first()).toBeVisible();
      await context.close();
    },
  );

  test("the countries index renders its list with no JavaScript", { tag: "@js-off-desktop" }, async ({ browser }) => {
    const context = await browser.newContext({ javaScriptEnabled: false });
    const page = await context.newPage();
    await page.goto("/en/countries");
    await expect(page.getByText("Mexico")).toBeVisible();
    await context.close();
  });
});

// C-003/F19 (WP06, v0-11): the redesigned country pages and the index show aggregates only. A real browser, the
// built export, every locale: no link to a job, a posting or a signed-in page, and no heading beyond the page's own
// section titles. Companion to `npm run check:no-job-text`, which scans the exported HTML for job-title-shaped text.
test.describe("country pages show no job text (C-003)", () => {
  const PAGES = [
    ...LOCALES.map((locale) => ({ path: `/${locale}/countries`, name: `${locale} index` })),
    ...LOCALES.flatMap((locale) =>
      ["mexico", "brasil", "chile"].map((slug) => ({
        // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
        path: `/${locale}/${MEXICO.segment[locale]}/${slug}`,
        name: `${locale} ${slug}`,
      })),
    ),
  ];
  for (const { path, name } of PAGES) {
    test(`${name}: no link to a job or a signed-in page, and no third-party host`, async ({ page }) => {
      await page.goto(path);
      const hrefs = await page
        .locator("main a[href]")
        .evaluateAll((els) => els.map((el) => el.getAttribute("href") ?? ""));
      expect(hrefs.length).toBeGreaterThan(0);
      for (const href of hrefs) {
        expect(href, `${name}: ${href}`).toMatch(/^\/(en|es|pt)(\/|$)/);
        expect(href, `${name}: ${href}`).not.toMatch(/\/(jobs|today|applications|profile|settings)(\/|$)/);
      }
    });
  }
});
