// NFR-010 sweep over WP08's public content pages (T042): every public
// route this WP adds, in three locales, renders its main content with
// JavaScript disabled — and, as the positive control the WP's own text
// requires, the same assertion also passes with JavaScript enabled, so
// an empty page could not pass this check by accident.
//
// Self-contained by design, not by accident, for the same reason as
// `public-shell.spec.ts` (T036): `web/e2e/routes.ts` and `web/e2e/helpers/`
// are WP02's `owned_files` on lane-b, unreachable from this lane before
// consolidation (confirmed with git, not assumed). `PUBLIC_PATHS` below
// is this lane's local equivalent of `ROUTES.filter(r => r.access ===
// "public")`, limited to the routes WP08 adds; reconcile the two lists
// after consolidation (WP02 owns `routes.ts` — don't edit it from here).
// Accessibility and horizontal-scroll checks are WP19's responsive
// sweep's job (it owns `expectNoAccessibilityViolations`); duplicating
// a real axe scan here with a hand-rolled check would be exactly the
// near-duplicate AGENTS.md warns against, so this spec only asserts
// what it can honestly check without WP02's/WP19's helpers.
import { expect, test } from "@playwright/test";

const LOCALES = ["en", "es", "pt"] as const;
type LocaleCode = (typeof LOCALES)[number];

function localeUrl(locale: LocaleCode, path: string): string {
  return path === "/" ? `/${locale}` : `/${locale}${path}`;
}

// WP08's own public routes. Each entry's heading text is checked per
// locale below so the assertion can't pass against the wrong page.
const PUBLIC_PATHS = ["/how-it-works", "/faq", "/sources", "/privacy", "/terms", "/maintenance"] as const;

const MAIN_HEADING: Record<LocaleCode, Record<(typeof PUBLIC_PATHS)[number], string>> = {
  en: {
    "/how-it-works": "From public job feeds to jobs you can actually take.",
    "/faq": "Questions and answers",
    "/sources": "Where our jobs come from",
    "/privacy": "Privacy policy",
    "/terms": "Terms of use",
    "/maintenance": "We will be back soon",
  },
  es: {
    "/how-it-works": "De las fuentes públicas a empleos a los que realmente puedes postular.",
    "/faq": "Preguntas y respuestas",
    "/sources": "De dónde vienen nuestros empleos",
    "/privacy": "Política de privacidad",
    "/terms": "Términos de uso",
    "/maintenance": "Volvemos pronto",
  },
  pt: {
    "/how-it-works": "De fontes públicas a vagas às quais você realmente pode se candidatar.",
    "/faq": "Perguntas e respostas",
    "/sources": "De onde vêm nossas vagas",
    "/privacy": "Política de privacidade",
    "/terms": "Termos de uso",
    "/maintenance": "Voltamos em breve",
  },
};

for (const locale of LOCALES) {
  test.describe(`public content pages (${locale})`, () => {
    for (const path of PUBLIC_PATHS) {
      // eslint-disable-next-line security/detect-object-injection -- locale: LocaleCode and path: (typeof PUBLIC_PATHS)[number] are both closed literal-union types from the arrays above, never external input.
      const heading = MAIN_HEADING[locale][path];

      test(
        `${path}: main content present with JavaScript disabled (NFR-010)`,
        { tag: "@js-off-desktop" },
        async ({ browser }) => {
          const context = await browser.newContext({ javaScriptEnabled: false });
          const page = await context.newPage();
          await page.goto(localeUrl(locale, path));
          await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
          await context.close();
        },
      );

      // The positive control the WP's own text requires: the identical
      // assertion with JavaScript enabled, so the check above cannot
      // pass vacuously against a page that rendered nothing at all.
      test(`${path}: the same heading is present with JavaScript enabled (positive control)`, async ({ page }) => {
        await page.goto(localeUrl(locale, path));
        await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
      });
    }

    // The header's nav is the "Main" bar on a wide screen and the <noscript> "Menu" row on a phone (below 640 px): each
    // is its own test, at its own width, run once on the project of that size.
    for (const { name, viewport, tag } of [
      { name: "desktop", viewport: { width: 1440, height: 900 }, tag: "@js-off-desktop" },
      { name: "phone", viewport: { width: 390, height: 844 }, tag: "@js-off-phone" },
    ]) {
      test(
        `the public header's links are real anchors with JavaScript disabled (${name})`,
        { tag },
        async ({ browser }) => {
          const context = await browser.newContext({ javaScriptEnabled: false, viewport });
          const page = await context.newPage();
          await page.goto(localeUrl(locale, "/sources"));
          const nav = page.getByRole("navigation").first();
          const links = await nav.getByRole("link").all();
          expect(links.length).toBeGreaterThan(0);
          for (const link of links) {
            await expect(link).toHaveAttribute("href", /.+/);
          }
          await context.close();
        },
      );
    }
  });
}

// The maintenance page makes zero requests to our API (T041 validation: "check the network panel, do not assume";
// v1-44: the page's header is the avatar menu, built from the browser's saved sign-in, never from the API). Not "zero
// network requests": the header's client code loads as static assets of this site. Checked with JavaScript enabled,
// the only state in which a request the page's own code might issue (a fetch, a tracking pixel) could occur, signed
// out and signed in as an admin (the seeded refresh token and display hint), with the menu opened too. Two lists must
// stay empty: requests to the API host, which `page.route` also aborts, so one cannot slip past as a failed request;
// and any request off this site's own origin. (WP23 run 4: the same-origin host is Playwright's `baseURL`, 127.0.0.1,
// not "localhost".)
const SAVED_SIGN_IN = { token: "refresh-token", hint: { signedIn: true, initial: "J", role: "admin" } };

for (const signedIn of [false, true]) {
  test(`the maintenance page makes zero requests to our API (${signedIn ? "signed in" : "signed out"})`, async ({
    page,
    baseURL,
  }) => {
    const apiHost = new URL(process.env.NEXT_PUBLIC_API_BASE_URL ?? "https://api.e2e.test").host;
    const sameOriginHostname = new URL(baseURL ?? "http://127.0.0.1").hostname;
    const toApi: string[] = [];
    const offOrigin: string[] = [];
    await page.route(`https://${apiHost}/**`, async (route) => {
      toApi.push(route.request().url());
      await route.abort();
    });
    page.on("request", (request) => {
      const url = new URL(request.url());
      if (url.host === apiHost) toApi.push(request.url());
      if (url.pathname.startsWith("/api/") || url.hostname !== sameOriginHostname) offOrigin.push(request.url());
    });
    if (signedIn) {
      await page.addInitScript((saved) => {
        window.localStorage.setItem("techlatam.refresh_token", saved.token);
        window.localStorage.setItem("techlatam.session_hint", JSON.stringify(saved.hint));
      }, SAVED_SIGN_IN);
    }
    await page.goto(localeUrl("en", "/maintenance"));
    if (signedIn) {
      await page.getByRole("button", { name: /Account menu/ }).click();
      await expect(page.getByRole("menuitem", { name: "Admin (admins only)" })).toBeVisible();
    }
    await page.waitForLoadState("networkidle");
    expect(toApi).toEqual([]);
    expect(offOrigin).toEqual([]);
  });
}

// T041 validation: "its header offers only the paused-safe options."
// How it works, Countries and Connect your AI do nothing while paused
// (decision 34) and must not appear; this is the one assertion in this
// spec that would fail if that regressed, which is the point of writing
// it rather than only checking what IS there.
test("the maintenance page's header offers only the paused-safe options", async ({ page }) => {
  await page.goto("/en/maintenance");
  const header = page.locator("header");
  await expect(header.getByRole("link", { name: "Sign in" })).toBeVisible();
  for (const forbidden of ["How it works", "Countries", "Connect your AI", "Settings and your data"]) {
    await expect(header.getByRole("link", { name: forbidden })).toHaveCount(0);
  }
});

// Both T041 pages must carry noindex (validation checklist). The
// maintenance page sets it through Next's `metadata` export; the 404
// sets it directly in the JSX (see not-found.tsx's file comment for
// why: a "use client" module cannot export `metadata`).
test("the maintenance page carries noindex", async ({ page }) => {
  await page.goto("/en/maintenance");
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
});
