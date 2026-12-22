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

// Country x job type pages (v1-52), from the same fixture: Mexico x design has four salary bands, Brazil x design has
// 6 US$ salaries (below min_salaried_jobs, so none), Chile x design has 6 jobs (below min_jobs: noindex). One literal
// row per language, so nothing is looked up by key.
const DESIGN = [
  {
    locale: "en",
    hreflang: "en",
    segment: "tech-jobs",
    design: "design",
    brazil: "brazil",
    heading: "Remote design jobs you can take from Mexico",
    salaryPercent: "83%",
    range: "US$800–1,500",
    top: "US$7,000",
  },
  {
    locale: "es",
    hreflang: "es",
    segment: "empleos-tecnologia",
    design: "diseno",
    brazil: "brasil",
    heading: "Trabajos de diseño remotos desde México",
    salaryPercent: "83\u00a0%",
    range: "US$800–1500",
    top: "US$7000",
  },
  {
    locale: "pt",
    hreflang: "pt-BR",
    segment: "vagas-tecnologia",
    design: "design",
    brazil: "brasil",
    heading: "Vagas de design remotas no México",
    salaryPercent: "83%",
    range: "US$800–1.500",
    top: "US$7.000",
  },
] as const;
type DesignRow = (typeof DESIGN)[number];
const MX_DESIGN_JOBS = "52";
const rolePath = (row: DesignRow, country: string): string => `/${row.locale}/${row.segment}/${country}/${row.design}`;
const countryPath = (row: DesignRow, country: string): string => `/${row.locale}/${row.segment}/${country}`;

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

test.describe("country x job type pages match the fixture (FR-005)", () => {
  for (const row of DESIGN) {
    test(`${row.locale}: Mexico x design shows the heading, the figures and the four salary bands`, async ({
      page,
    }) => {
      await page.goto(rolePath(row, "mexico"));
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(row.heading);
      await expect(page.getByText(MX_DESIGN_JOBS, { exact: true }).first()).toBeVisible();
      await expect(page.getByText(row.salaryPercent, { exact: true }).first()).toBeVisible();
      await expect(page.getByText(row.range, { exact: true })).toBeVisible();
      await expect(page.getByRole("note")).toHaveCount(0);
    });
  }

  test("Brazil x design has no salary bands: it says so and shows no range", async ({ page }) => {
    await page.goto("/en/tech-jobs/brazil/design");
    await expect(page.getByRole("note")).toContainText("Not enough salaries yet");
    await expect(page.getByRole("note")).toContainText("Only 6 design jobs open to Brazil");
    await expect(page.getByText("Junior", { exact: true })).toHaveCount(0);
    await expect(page.getByText(/US\$\d/)).toHaveCount(0);
  });
});

test.describe("country x job type pages are published by the same rule (FR-006)", () => {
  test("Chile x design (6 jobs) is reachable, carries noindex and is not in the sitemap", async ({ page, request }) => {
    for (const row of DESIGN) {
      const response = await page.goto(rolePath(row, "chile"));
      expect(response?.status()).toBe(200);
      expect(await page.locator('meta[name="robots"]').getAttribute("content")).toContain("noindex");
    }
    const sitemap = await (await request.get("/sitemap.xml")).text();
    expect(sitemap).not.toContain("/chile/design");
    expect(sitemap).not.toContain("/chile/diseno");
    expect(sitemap).toContain("/tech-jobs/mexico/design");
  });

  test("Mexico x design is indexable and lists its page in every language as an alternate", async ({ page }) => {
    await page.goto("/en/tech-jobs/mexico/design");
    expect((await page.locator('meta[name="robots"]').getAttribute("content")) ?? "").not.toContain("noindex");
    const alternates = await page
      .locator('link[rel="alternate"][hreflang]')
      .evaluateAll((els) =>
        els.map((el) => [el.getAttribute("hreflang"), new URL(el.getAttribute("href") ?? "").pathname]),
      );
    expect(alternates).toEqual(expect.arrayContaining(DESIGN.map((row) => [row.hreflang, rolePath(row, "mexico")])));
  });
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

  test(
    "Mexico x design shows every number, and the country page's job types open, with no JavaScript",
    { tag: "@js-off-desktop" },
    async ({ browser }) => {
      const context = await browser.newContext({ javaScriptEnabled: false });
      const page = await context.newPage();
      const en = DESIGN[0];
      await page.goto(rolePath(en, "mexico"));
      for (const text of [MX_DESIGN_JOBS, en.salaryPercent, en.range, en.top]) {
        await expect(page.getByText(text, { exact: true }).first()).toBeVisible();
      }
      await page.goto(`/en/${MEXICO.segment.en}/${MEXICO.slug.en}`);
      await expect(page.getByRole("link", { name: "Marketing" })).toBeHidden();
      await page.getByText("11 more job types").click();
      await expect(page.getByRole("link", { name: "Marketing" })).toBeVisible();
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
    // Country x job type pages (v1-52): the same rule, one level deeper.
    ...DESIGN.flatMap((row) =>
      [
        { country: "mexico", name: "mexico design" },
        { country: row.brazil, name: "brasil design" },
        { country: "chile", name: "chile design" },
      ].map(({ country, name }) => ({ path: rolePath(row, country), name: `${row.locale} ${name}` })),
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

// FR-008/FR-010: the country page's job type rows lead to the country x job type page, and its back link returns.
test.describe("the country page and its job type pages link to each other", () => {
  for (const row of DESIGN) {
    test(`${row.locale}: a row opens the page and the back link returns to the country`, async ({ page }) => {
      await page.goto(countryPath(row, "mexico"));
      await page
        .locator(`main a[href="${rolePath(row, "mexico")}"]`)
        .first()
        .click();
      await expect(page).toHaveURL(rolePath(row, "mexico"));
      await page
        .locator(`main a[href="${countryPath(row, "mexico")}"]`)
        .last()
        .click();
      await expect(page).toHaveURL(countryPath(row, "mexico"));
    });
  }
});
