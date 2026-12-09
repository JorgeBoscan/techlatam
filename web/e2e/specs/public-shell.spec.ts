// Public shell e2e (T036): proves F9's "same items and wording on every
// public page" by enumerating routes instead of hardcoding one page.
//
// Self-contained by design, not by accident: `web/e2e/routes.ts` and
// `web/e2e/helpers/` are WP02's owned_files on lane-b, which only merges
// into this mission at consolidation — approval of a WP does not merge
// its lane, so lane-b's files are genuinely unreachable from this lane
// until then (confirmed with git, not assumed; see this WP's handover
// note). Importing them here would leave a spec that cannot resolve its
// own imports in review. The route list below is a local equivalent of
// `ROUTES` in routes.ts, filtered to `access: "public"`; reconcile the
// two after consolidation (WP02 owns routes.ts — don't edit it from here).
//
// Deferred to WP19's sweeps (which own them anyway): the horizontal-
// scroll, touch-target and accessibility checks WP02's helpers provide.
// Reimplementing them here would be a near-duplicate of WP02's own
// `expectNoHorizontalPageScroll`/`expectTouchTargets`/
// `expectNoAccessibilityViolations` (AGENTS.md: "No near-duplicate
// functions ... generalize or refactor instead" — the generalization
// already exists, on the other side of a lane boundary this WP can't
// cross before consolidation). This spec only asserts what it can
// honestly check without them.
//
// Also deferred, for a different reason (review cycle 1, item 5): a
// cross-page "the item set is identical on every public page" assertion.
// With PUBLIC_PATHS holding this lane's one public route, that assertion
// would compare the page's link list with itself and pass unconditionally
// — it cannot catch a dropped item, which is the entire property such an
// assertion exists for. WP19's responsive.spec.ts owns this property for
// real: it enumerates every route from WP02's routes.ts ROUTES, across
// every public page WP08/WP09 add. A test that cannot fail should not
// exist, so it is not here; the per-page "header shows the exact F9 item
// set" test below still tests something real and stays.
import { expect, test } from "@playwright/test";

const LOCALES = ["en", "es", "pt"] as const;

// Local equivalent of routes.ts's `ROUTES.filter(r => r.access === "public")`.
const PUBLIC_PATHS = ["/"];

const NAV_ITEM_NAMES: Record<(typeof LOCALES)[number], readonly string[]> = {
  en: ["How it works", "Countries", "Connect your AI", "FAQ"],
  es: ["Cómo funciona", "Países", "Conecta tu IA", "Preguntas frecuentes"],
  pt: ["Como funciona", "Países", "Conecte sua IA", "Perguntas frequentes"],
};

// WP23 run 5, ITEM 1: verified with a throwaway Playwright probe against
// the real built page (`page.getByRole("navigation").all()` at 390x844,
// JS on, on "/"): the OLD `page.getByRole("navigation").first()` did not
// resolve to a CSS-hidden duplicate of the item set. Playwright's
// `getByRole` walks the accessibility tree, which drops a `display:none`
// element (Tailwind's `hidden`, unqualified by a `md:` override below
// 768px) entirely — so `DesktopNav` (`header-nav.tsx`, `hidden md:flex`)
// was never a candidate on a phone viewport at all, and `MobileMenuPanel`
// (`md:hidden`, only mounted once the hamburger sets `menuOpen`) was not
// in the DOM either. The ONLY `role="navigation"` landmark left standing
// was the page's own footer (`footer.tsx`, aria-label "Footer"/"Pie de
// página"/"Rodapé") — confirmed by the probe, which returned exactly one
// match with that label. `.first()` silently measured the footer's links,
// not the header's, which is why the subsequent `nav.getByRole("link",
// { name })` for an F9 item never found anything. Fixed by resolving the
// landmark the phone UI actually gates the item set behind: open the
// hamburger and scope to `MobileMenuPanel`'s own aria-label ("Menu"/
// "Menú"/"Menu") on narrow viewports, or `DesktopNav`'s ("Main"/
// "Principal") on wide ones — never an unqualified `.first()`. These
// labels and the button's own name (`header-actions.tsx`'s `openMenu`/
// `menuLabel` keys) are hardcoded here, matching this file's own
// NAV_ITEM_NAMES precedent, because e2e specs never import `src/` (they
// test the built static export as a black box, not the source).
const OPEN_MENU_BUTTON_NAME: Record<(typeof LOCALES)[number], string> = {
  en: "Open menu",
  es: "Abrir menú",
  pt: "Abrir menu",
};
const MOBILE_NAV_LABEL: Record<(typeof LOCALES)[number], string> = { en: "Menu", es: "Menú", pt: "Menu" };
const DESKTOP_NAV_LABEL: Record<(typeof LOCALES)[number], string> = { en: "Main", es: "Principal", pt: "Principal" };

function localeUrl(locale: string, path: string): string {
  // next.config.ts has no trailingSlash: "/en" (not "/en/") is the root,
  // "/en/foo" a nested page — see src/i18n/locales.ts's localePath comment.
  return path === "/" ? `/${locale}` : `/${locale}${path}`;
}

for (const locale of LOCALES) {
  test.describe(`public shell (${locale})`, () => {
    for (const path of PUBLIC_PATHS) {
      test(`${path}: header shows the exact F9 item set`, async ({ page }) => {
        await page.goto(localeUrl(locale, path));
        // The landing's header (docs/design/pages/Main.dc.html) swaps the nav
        // for a menu button at 820 px and below; this project's "phone"
        // viewport (390px) is below it, "desktop" (1440px) above.
        const isNarrow = (page.viewportSize()?.width ?? 0) <= 820;
        if (isNarrow) {
          // The item set lives behind the menu button at 820px and below (the
          // landing's menu panel only mounts once it is open) — open it so
          // this test measures what a phone user actually sees.
          // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
          await page.getByRole("button", { name: OPEN_MENU_BUTTON_NAME[locale] }).click();
        }
        const nav = page.getByRole("navigation", {
          // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
          name: isNarrow ? MOBILE_NAV_LABEL[locale] : DESKTOP_NAV_LABEL[locale],
        });
        // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
        for (const name of NAV_ITEM_NAMES[locale]) {
          await expect(nav.getByRole("link", { name })).toBeVisible();
        }
      });
    }
  });
}

test("the landing page is readable with JavaScript disabled (NFR-010)", async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage();
  await page.goto("/en");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
  // Review cycle 1 item 1: with JS off, LocaleMenu never hydrates over its
  // Suspense fallback, so the fallback IS the language control. Prove it
  // is actually there and usable, not just that *some* header renders.
  await expect(page.getByRole("navigation", { name: "Language" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Español" })).toBeVisible();
  await context.close();
});

test("the footer sits at the bottom of the viewport on a short page, with no vertical page scroll", async ({
  page,
}) => {
  // A tall viewport stands in for "a deliberately short page" (T033):
  // WP02's fixtures/ are not in this lane to build a real short fixture
  // from, but the flex-column wrapper in (public)/layout.tsx must behave
  // the same way regardless of which page is short, so this still
  // exercises the real mechanism. 8000px clears the measured content
  // height of every locale (about 7.3k px at 390 after the 0.6 landing) with
  // margin, so the viewport — not the content — sets scrollHeight here.
  await page.setViewportSize({ width: 390, height: 8000 });
  await page.goto("/en");
  const scrollHeight = await page.evaluate(() => document.documentElement.scrollHeight);
  const clientHeight = await page.evaluate(() => document.documentElement.clientHeight);
  // No page-level vertical scrollbar: the document is exactly as tall as
  // its content plus the viewport fill, never taller.
  expect(scrollHeight).toBeLessThanOrEqual(clientHeight + 1);
  const footerBottom = await page.locator("footer").evaluate((el) => el.getBoundingClientRect().bottom);
  expect(Math.abs(footerBottom - 8000)).toBeLessThan(2);
});

// NFR-005: nothing on the landing moves while it loads and hydrates. The server-rendered header has
// to be laid out like the hydrated one (one row), or `main` jumps when the buttons fold up (CLS 0.184
// on a phone before the header was rebuilt). Runs in both projects, so at 390 and at 1440.
test("the landing's layout does not shift while it loads", async ({ page }) => {
  // Scripts arrive late, so the server-rendered page is painted first and hydrates after: a
  // header laid out differently before hydration then shows as a shift (a fast local load can
  // hydrate before the first paint and hide it).
  await page.route("**/*.js", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 800));
    await route.continue();
  });
  await page.goto("/en");
  await page.waitForLoadState("networkidle");
  // `buffered: true` replays every shift since navigation; the observer is created after hydration.
  const shift = await page.evaluate(
    () =>
      new Promise<number>((resolve) => {
        let total = 0;
        new PerformanceObserver((list) => {
          for (const entry of list.getEntries()) {
            const { hadRecentInput, value } = entry as PerformanceEntry & { hadRecentInput: boolean; value: number };
            if (!hadRecentInput) total += value;
          }
        }).observe({ type: "layout-shift", buffered: true });
        setTimeout(() => {
          resolve(total);
        }, 1000);
      }),
  );
  expect(shift).toBeLessThan(0.01);
});
