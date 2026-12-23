// Job detail e2e (T078, FR-036). `make e2e` has no `playwright.config.*`
// in this lane (WP12's precedent — see `signin-shell.spec.ts`'s header
// comment); this spec could not be run through `make e2e` here.
//
// It was verified instead, the same way as `today.spec.ts`'s header
// comment describes, by driving a real Chrome (via the installed
// `playwright-core`, `executablePath` pointed at the system Chrome — this
// sandbox could not download Playwright's own browser binaries) against
// `next dev` with `NEXT_PUBLIC_API_MOCK=1` and confirming the full page
// (breadcrumbs, source badge, analysis, status select, "Open posting")
// renders. A genuine `next build && npx serve out` round trip was also run
// to verify the routing decision end to end: the static export served the
// correct file for `/en/jobs?id=<anything>` regardless of the id (the
// claim this spec's first test below checks). The empty-body symptom seen
// when serving that export's `out/` directly with no API behind it is NOT
// a hydration bug (`docs/DECISIONS.md`'s 2026-12-02 WP15 row corrects an
// earlier WP15 row, since removed, that attributed this to Next
// 16/Turbopack) — it is `NEXT_PUBLIC_API_BASE_URL`
// being absent from that one-off build, which this spec's own dev-server
// verification sidesteps. See this WP's handover note for the full trace.
//
// Self-contained by design, like WP07/WP09/WP12/WP14's specs: no import
// from `web/e2e/routes.ts` or `web/e2e/helpers/`, which are WP02's
// owned_files on lane-b and unreachable from this lane until
// consolidation.
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

const LOCALES = ["en", "es", "pt"] as const;
// 360px is `web/AGENTS.md`'s supported floor ("every page must work from
// 360 px … no horizontal page scroll"); the project-level viewports in
// `playwright.config.ts` stop at 390 (WP19's cancelled sweep was the one
// meant to cover 360 for every page), so it is added explicitly here via
// `setViewportSize`, the same mechanism the other two widths already use.
const VIEWPORTS: readonly { readonly width: number; readonly height: number; readonly label: string }[] = [
  { width: 360, height: 800, label: "360x800 (floor)" },
  { width: 390, height: 844, label: "390x844 (phone)" },
  { width: 1440, height: 900, label: "1440x900 (desktop)" },
];

// A deterministic fixture id from `api-mock/fixtures/jobs.ts` (`jobId(5)`),
// not the three hard-coded fixtures (0/1/2) other specs reserve.
const A_REAL_JOB_ID = "00000000-0000-4000-8000-000000000005";
// `jobId(6)`: every "From the posting" fact known (api-mock fixtures: FULL_FACTS_JOB_ID).
const FULL_FACTS_JOB_ID = "00000000-0000-4000-8000-000000000006";
const AN_UNKNOWN_JOB_ID = "00000000-0000-4000-8000-999999999999";
// `jobId(1)`, one of the three reserved fixtures: a 300-char, space-less
// title (and an equally long company name) with no natural break point,
// chosen deliberately so a layout that merely relies on word-wrap still
// overflows (review cycle 5, finding 1 and finding 2) — the regression
// `A_REAL_JOB_ID`'s short, generated title could never exercise.
const LONG_TITLE_JOB_ID = "00000000-0000-4000-8000-000000000001";

/** The must-match rows of JobDetail.dc.html's "From the posting" card (spec v0-17, items 1 and 3-8), per locale. */
const FACT_ROWS: Record<(typeof LOCALES)[number], readonly (readonly [string, string | RegExp])[]> = {
  en: [
    ["Location", /\S/],
    ["Work mode", /\S/],
    ["Salary", /^USD 3,000–4,000 per month · gross \(as published\)$/],
    ["Hiring model", "Contractor through an employer of record · paid in USD"],
    ["Languages", "English C1 required"],
    ["Seniority", "senior (from title)"],
    ["Required skills", "Go, PostgreSQL, AWS, Kubernetes, gRPC, Terraform"],
    ["Posted", "Dec 1, 2026"],
  ],
  es: [
    ["Ubicación", /\S/],
    ["Modalidad", /\S/],
    ["Salario", / · bruto \(según la oferta\)$/],
    ["Contratación", "Contratista a través de un Employer of Record (EOR) · pago en USD"],
    ["Idiomas", "Inglés C1 obligatorio"],
    ["Nivel", "senior (por el título)"],
    ["Habilidades requeridas", "Go, PostgreSQL, AWS, Kubernetes, gRPC, Terraform"],
    ["Publicada", "1 dic 2026"],
  ],
  pt: [
    ["Localização", /\S/],
    ["Modalidade", /\S/],
    ["Salário", / · bruto \(conforme a vaga\)$/],
    ["Contratação", "Prestador de serviços (PJ) por meio de um Employer of Record (EOR) · pagamento em USD"],
    ["Idiomas", "Inglês C1 obrigatório"],
    ["Nível", "senior (pelo título)"],
    ["Habilidades exigidas", "Go, PostgreSQL, AWS, Kubernetes, gRPC, Terraform"],
    ["Publicada", "1 de dez. de 2026"],
  ],
};

function jobUrl(locale: string, id?: string): string {
  return id ? `/${locale}/jobs?id=${id}` : `/${locale}/jobs`;
}

/**
 * `getByRole("alert")`, scoped away from Next's own
 * `#__next-route-announcer__` (`next/dist/client/route-announcer.js`):
 * an always-mounted, visually-hidden-but-not-zero-size `<p role="alert"
 * aria-live="assertive">` every Next app ships for screen readers. Once
 * hydration completes it resolves alongside our own `JobDetailMessage`
 * alert and turns a plain `getByRole("alert")` into a Playwright
 * strict-mode violation (observed: 2 elements, non-deterministically,
 * depending on whether hydration has finished yet) — not one of this
 * repo's own `role="alert"` sites, and not something the app may
 * suppress (it is a real accessibility feature for actual screen reader
 * users), so the test excludes it by id instead.
 */
function notFoundAlert(page: Page): Locator {
  return page.locator('[role="alert"]:not(#__next-route-announcer__)');
}

for (const locale of LOCALES) {
  test.describe(`Job detail (${locale})`, () => {
    for (const viewport of VIEWPORTS) {
      test(`${viewport.label}: no horizontal page scroll`, async ({ page }) => {
        await page.setViewportSize(viewport);
        // The long-title fixture, not `A_REAL_JOB_ID`: a short, generated
        // title can never reproduce the overflow this test exists to
        // catch (review cycle 5, findings 1-3).
        await page.goto(jobUrl(locale, LONG_TITLE_JOB_ID));
        // `/status|estado/i` also happens to match pt's `detail.statusLabel`
        // ("Status" — identical to English), so this locator currently
        // passes for pt by coincidence, not because it matches pt's string.
        // If pt's `statusLabel` is ever translated away from the literal
        // word "Status", this locator must gain a pt-specific alternative
        // or it will stop finding the control in that locale.
        await expect(page.getByRole("combobox", { name: /status|estado/i })).toBeVisible();

        const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
        const clientWidth = await page.evaluate(() => document.documentElement.clientWidth);
        expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
      });
    }

    test("renders the source badge, our score and the status control for a real job", async ({ page }) => {
      await page.goto(jobUrl(locale, A_REAL_JOB_ID));
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      // The source is disclosed in the mono tag under the title (JobDetail.dc.html): its name and retrieval date.
      await expect(page.getByTestId("source-tag")).toContainText(/Himalayas|Greenhouse|example\.org/);
      // See the first test's comment on `/status|estado/i`'s pt coincidence.
      await expect(page.getByRole("combobox", { name: /status|estado/i })).toBeVisible();
      // No apply-on-behalf action: the only outbound control is a link to the posting.
      const openPosting = page.getByRole("link", { name: /open posting|abrir la oferta|abrir a vaga/i }).first();
      await expect(openPosting).toHaveAttribute("target", "_blank");
      await expect(openPosting).toHaveAttribute("rel", "noopener noreferrer");
    });

    for (const viewport of VIEWPORTS.filter((v) => v.width !== 360)) {
      test(`${viewport.label}: "From the posting" shows every known row, in order, with its value`, async ({
        page,
      }) => {
        await page.setViewportSize(viewport);
        await page.goto(jobUrl(locale, FULL_FACTS_JOB_ID));
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        // eslint-disable-next-line security/detect-object-injection -- `locale` is one of the three constants above.
        const expected = FACT_ROWS[locale];
        const anchorLabel = expected[3]?.[0] ?? ""; // "Hiring model": found only in this card
        // The phone keeps the rows inside the collapsed "From the posting" <details>; the desktop card is always open.
        // Matched by the exact label, not `hasText`: pt's "Work mode and employment type" row also contains "Contratação".
        const card =
          viewport.width < 640
            ? page.locator("details").filter({ has: page.getByText(anchorLabel, { exact: true }) })
            : page;
        if (viewport.width < 640) await card.locator("summary").click();
        const anchor = card.getByText(anchorLabel, { exact: true });
        await expect(anchor).toBeVisible();
        const rows = anchor.locator("xpath=../../div"); // label -> row -> every row of the list
        await expect(rows).toHaveCount(expected.length);
        for (const [index, [label, value]] of expected.entries()) {
          const row = rows.nth(index);
          await expect(row.locator("span").first()).toHaveText(label);
          await expect(row.locator("span").nth(1)).toHaveText(value);
        }
        const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
        const clientWidth = await page.evaluate(() => document.documentElement.clientWidth);
        expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
      });
    }

    test("a missing id shows a real message and a route back, not a blank page", async ({ page }) => {
      await page.goto(jobUrl(locale));
      const alert = notFoundAlert(page);
      await expect(alert).toBeVisible();
      // Scoped to the alert, not `.first()`: the header nav and bottom tab
      // bar each have their own "Today" link, so an unscoped locator
      // resolves to 3 elements (Playwright strict-mode violation) and
      // `.first()` would just pick one of those nav links — passing even
      // if `JobDetailMessage` rendered no back link at all, which is
      // exactly what this test exists to catch.
      await expect(alert.getByRole("link", { name: /today|hoy|hoje/i })).toBeVisible();
    });

    test("an id absent from the fixtures shows the same 'not found' message and a route back", async ({ page }) => {
      await page.goto(jobUrl(locale, AN_UNKNOWN_JOB_ID));
      const alert = notFoundAlert(page);
      await expect(alert).toBeVisible();
      // See the previous test's comment on why this is scoped to the alert.
      await expect(alert.getByRole("link", { name: /today|hoy|hoje/i })).toBeVisible();
    });

    test("the posting link and the status control are each independently reachable by keyboard", async ({ page }) => {
      await page.goto(jobUrl(locale, A_REAL_JOB_ID));
      // See the first test's comment on `/status|estado/i`'s pt coincidence.
      await expect(page.getByRole("combobox", { name: /status|estado/i })).toBeVisible();

      await page.keyboard.press("Tab"); // skip link / first focusable shell control
      let reachedPostingLink = false;
      let reachedStatusControl = false;
      for (let i = 0; i < 25 && !(reachedPostingLink && reachedStatusControl); i += 1) {
        const role = await page.evaluate(
          () => document.activeElement?.getAttribute("role") ?? document.activeElement?.tagName.toLowerCase(),
        );
        const name = await page.evaluate(() => {
          const el = document.activeElement;
          // A select's name is its visible <label> ("Status"), not the text of its options.
          const label = el instanceof HTMLSelectElement ? el.labels[0]?.textContent : undefined;
          return el?.getAttribute("aria-label") ?? label ?? el?.textContent;
        });
        if (role === "a" && /open posting|abrir la oferta|abrir a vaga/i.test(name ?? "")) reachedPostingLink = true;
        if (role === "select" && /status|estado/i.test(name ?? "")) reachedStatusControl = true;
        await page.keyboard.press("Tab");
      }
      expect(reachedPostingLink).toBe(true);
      expect(reachedStatusControl).toBe(true);
    });

    // Checkpoint 12 ("returning from detail preserves Today's scroll
    // position"), deferred to this WP explicitly by WP14's cycle-1 review
    // ("the pagehide dependency on a full-document navigation is
    // unrecorded for WP15"). `JobCard`'s title link is a plain `<a href>`
    // (job-card.tsx's own comment: "never next/link... swapping this for a
    // client-side transition would make that feature go silently inert"),
    // which is the one thing that makes `pagehide` fire on the way out and
    // a full remount run `useScrollRestoration`'s restore loop on the way
    // back. Same unexecutable-but-statically-auditable status as the rest
    // of this file (see the header comment).
    test("returning from a job's detail page restores Today's scroll position", async ({ page }) => {
      await page.goto(`/${locale}/today`);
      const firstArticle = page.getByRole("article").first();
      await expect(firstArticle).toBeVisible();

      // Scroll down so there is a non-zero position to lose if restoration
      // fails — but only by half the first article's own top offset, not a
      // fixed 400px. A fixed, larger scroll pushes the article being
      // clicked below (phone) or above (desktop) the fold, and
      // `Locator.click()` auto-scrolls its target back into view as part
      // of its actionability checks before the click — which resets
      // `window.scrollY` to ~0 right before `pagehide` fires, failing this
      // test for a reason that has nothing to do with scroll restoration.
      // (Root-caused while investigating this finding: a fixed 390x844/
      // 1440x900 run of this test showed the article's `boundingBox().y`
      // go from ~169/238 to negative after `scrollTo(0, 400)`, and the
      // scrollY captured at `pagehide` was 0 as a direct result — the
      // mechanism under test was never exercised.)
      const articleBox = await firstArticle.boundingBox();
      const scrollAmount = Math.max(1, Math.floor((articleBox?.y ?? 2) / 2));
      await page.evaluate((amount) => {
        window.scrollTo(0, amount);
      }, scrollAmount);
      await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);

      await firstArticle.getByRole("link").first().click();
      await expect(page).toHaveURL(/\/jobs\?id=/);

      // Browser back is a full-document navigation too (not an SPA history
      // pop), so Today remounts from scratch — the saved `sessionStorage`
      // record (written on the detail page's own `pagehide`) is the only
      // thing that can bring the scroll position back.
      await page.goBack();
      await expect(page.getByRole("article").first()).toBeVisible();
      await expect.poll(() => page.evaluate(() => window.scrollY), { timeout: 5000 }).toBeGreaterThan(0);
    });
  });
}

// The three analysis states of the fixtures (src/lib/api-mock/fixtures/jobs.ts): #6 every component known and high
// confidence, #5 an unknown salary (medium), #10 two unknown components and low confidence.
const ALL_KNOWN_JOB_ID = FULL_FACTS_JOB_ID;
const NOT_STATED_JOB_ID = A_REAL_JOB_ID;
const LOW_CONFIDENCE_JOB_ID = "00000000-0000-4000-8000-000000000010";

const ANALYSIS_TEXT: Record<
  (typeof LOCALES)[number],
  { readonly rows: readonly string[]; readonly notStated: string; readonly lowConfidence: string }
> = {
  en: {
    rows: ["Role and title", "Skills coverage", "Seniority", "Salary", "Languages", "Work mode and employment type"],
    notStated: "Not stated",
    lowConfidence: "Confidence: low",
  },
  es: {
    rows: ["Rol y cargo", "Cobertura de habilidades", "Seniority", "Salario", "Idiomas", "Modalidad y tipo de empleo"],
    notStated: "No indicado",
    lowConfidence: "Confianza: baja",
  },
  pt: {
    rows: [
      "Função e cargo",
      "Cobertura de habilidades",
      "Senioridade",
      "Salário",
      "Idiomas",
      "Modalidade e tipo de contratação",
    ],
    notStated: "Não informado",
    lowConfidence: "Confiança: baixa",
  },
};

for (const locale of LOCALES) {
  test.describe(`Job detail, our analysis (${locale})`, () => {
    // eslint-disable-next-line security/detect-object-injection -- `locale` is one of the three constants above.
    const text = ANALYSIS_TEXT[locale];
    for (const viewport of VIEWPORTS.filter((v) => v.width !== 360)) {
      test(`${viewport.label}: six rows in order, the explanation, no 'Not stated' when all is known`, async ({
        page,
      }) => {
        await page.setViewportSize(viewport);
        await page.goto(jobUrl(locale, ALL_KNOWN_JOB_ID));
        const rows = page.locator("[data-row]");
        await expect(rows).toHaveCount(6);
        for (const [i, label] of text.rows.entries()) {
          await expect(rows.nth(i)).toContainText(label);
          await expect(rows.nth(i)).toContainText(/\d \/ \d/);
        }
        await expect(page.getByText(/work at the/)).toBeVisible();
        await expect(page.getByText(text.notStated)).toHaveCount(0);
        const { scrollWidth, clientWidth } = await page.evaluate(() => ({
          scrollWidth: document.documentElement.scrollWidth,
          clientWidth: document.documentElement.clientWidth,
        }));
        expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
      });

      test(`${viewport.label}: an unknown component says it is not stated, the bar stays`, async ({ page }) => {
        await page.setViewportSize(viewport);
        await page.goto(jobUrl(locale, NOT_STATED_JOB_ID));
        await expect(page.getByText(text.notStated)).toHaveCount(1);
        await expect(page.locator("[data-row]").nth(3)).toContainText(text.notStated);
        await expect(page.locator("[data-row] .bg-accent")).toHaveCount(6);
      });

      test(`${viewport.label}: low confidence is said in the page's language`, async ({ page }) => {
        await page.setViewportSize(viewport);
        await page.goto(jobUrl(locale, LOW_CONFIDENCE_JOB_ID));
        await expect(page.getByText(text.lowConfidence)).toBeVisible();
      });
    }

    test("phone: 'Score breakdown' is open and holds the six rows; desktop has no details", async ({ page }) => {
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto(jobUrl(locale, ALL_KNOWN_JOB_ID));
      const details = page.locator("details").filter({ has: page.locator("[data-row]") });
      await expect(details).toHaveJSProperty("open", true);
      await expect(details.locator("[data-row]")).toHaveCount(6);
      await page.setViewportSize({ width: 1440, height: 900 });
      await expect(page.locator("details").filter({ has: page.locator("[data-row]") })).toHaveCount(0);
    });
  });
}

// JobDetail.dc.html, phone: the Open posting / Save bar is the last item of the page and sticks to the bottom while
// scrolling, above the tab bar. Stuck, it must not slip under the tab bar; at the end of the page every section,
// opened, must be reachable above it (screens backlog, 2026-12-06).
test("390x844: the sticky action bar sits above the tab bar and every opened section scrolls clear of it", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(jobUrl("en", FULL_FACTS_JOB_ID));
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  for (const name of ["From the posting", "Apply kit"]) {
    await page.getByText(name, { exact: true }).click();
  }
  const bar = page.getByRole("link", { name: "Open posting", exact: true }).locator("xpath=..");
  const tabs = page.getByRole("navigation", { name: "Primary" });
  const box = async (locator: Locator): Promise<{ top: number; bottom: number }> => {
    const b = await locator.boundingBox();
    if (b === null) throw new Error("not laid out");
    return { top: b.y, bottom: b.y + b.height };
  };

  await page.evaluate(() => {
    window.scrollTo(0, 200);
  });
  expect((await box(bar)).bottom).toBeLessThanOrEqual((await box(tabs)).top + 0.5);

  await page.evaluate(() => {
    window.scrollTo(0, document.documentElement.scrollHeight);
  });
  const lastInKit = page.getByRole("button", { name: /mark as applied/i });
  await expect(lastInKit).toBeVisible();
  expect((await box(lastInKit)).bottom).toBeLessThanOrEqual((await box(bar)).top);
  expect((await box(bar)).bottom).toBeLessThanOrEqual((await box(tabs)).top + 0.5);
});
