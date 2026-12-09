# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: e2e/specs/public-shell.spec.ts >> public shell (pt) >> /: header shows the exact F9 item set
- Location: e2e/specs/public-shell.spec.ts:87:7

# Error details

```
Error: page.goto: Protocol error (Page.navigate): Cannot navigate to invalid URL
Call log:
  - navigating to "/pt", waiting until "load"

```

# Test source

```ts
  1   | // Public shell e2e (T036): proves F9's "same items and wording on every
  2   | // public page" by enumerating routes instead of hardcoding one page.
  3   | //
  4   | // Self-contained by design, not by accident: `web/e2e/routes.ts` and
  5   | // `web/e2e/helpers/` are WP02's owned_files on lane-b, which only merges
  6   | // into this mission at consolidation — approval of a WP does not merge
  7   | // its lane, so lane-b's files are genuinely unreachable from this lane
  8   | // until then (confirmed with git, not assumed; see this WP's handover
  9   | // note). Importing them here would leave a spec that cannot resolve its
  10  | // own imports in review. The route list below is a local equivalent of
  11  | // `ROUTES` in routes.ts, filtered to `access: "public"`; reconcile the
  12  | // two after consolidation (WP02 owns routes.ts — don't edit it from here).
  13  | //
  14  | // Deferred to WP19's sweeps (which own them anyway): the horizontal-
  15  | // scroll, touch-target and accessibility checks WP02's helpers provide.
  16  | // Reimplementing them here would be a near-duplicate of WP02's own
  17  | // `expectNoHorizontalPageScroll`/`expectTouchTargets`/
  18  | // `expectNoAccessibilityViolations` (AGENTS.md: "No near-duplicate
  19  | // functions ... generalize or refactor instead" — the generalization
  20  | // already exists, on the other side of a lane boundary this WP can't
  21  | // cross before consolidation). This spec only asserts what it can
  22  | // honestly check without them.
  23  | //
  24  | // Also deferred, for a different reason (review cycle 1, item 5): a
  25  | // cross-page "the item set is identical on every public page" assertion.
  26  | // With PUBLIC_PATHS holding this lane's one public route, that assertion
  27  | // would compare the page's link list with itself and pass unconditionally
  28  | // — it cannot catch a dropped item, which is the entire property such an
  29  | // assertion exists for. WP19's responsive.spec.ts owns this property for
  30  | // real: it enumerates every route from WP02's routes.ts ROUTES, across
  31  | // every public page WP08/WP09 add. A test that cannot fail should not
  32  | // exist, so it is not here; the per-page "header shows the exact F9 item
  33  | // set" test below still tests something real and stays.
  34  | import { expect, test } from "@playwright/test";
  35  | 
  36  | const LOCALES = ["en", "es", "pt"] as const;
  37  | 
  38  | // Local equivalent of routes.ts's `ROUTES.filter(r => r.access === "public")`.
  39  | const PUBLIC_PATHS = ["/"];
  40  | 
  41  | const NAV_ITEM_NAMES: Record<(typeof LOCALES)[number], readonly string[]> = {
  42  |   en: ["How it works", "Countries", "Connect your AI", "FAQ"],
  43  |   es: ["Cómo funciona", "Países", "Conecta tu IA", "Preguntas frecuentes"],
  44  |   pt: ["Como funciona", "Países", "Conecte sua IA", "Perguntas frequentes"],
  45  | };
  46  | 
  47  | // WP23 run 5, ITEM 1: verified with a throwaway Playwright probe against
  48  | // the real built page (`page.getByRole("navigation").all()` at 390x844,
  49  | // JS on, on "/"): the OLD `page.getByRole("navigation").first()` did not
  50  | // resolve to a CSS-hidden duplicate of the item set. Playwright's
  51  | // `getByRole` walks the accessibility tree, which drops a `display:none`
  52  | // element (Tailwind's `hidden`, unqualified by a `md:` override below
  53  | // 768px) entirely — so `DesktopNav` (`header-nav.tsx`, `hidden md:flex`)
  54  | // was never a candidate on a phone viewport at all, and `MobileMenuPanel`
  55  | // (`md:hidden`, only mounted once the hamburger sets `menuOpen`) was not
  56  | // in the DOM either. The ONLY `role="navigation"` landmark left standing
  57  | // was the page's own footer (`footer.tsx`, aria-label "Footer"/"Pie de
  58  | // página"/"Rodapé") — confirmed by the probe, which returned exactly one
  59  | // match with that label. `.first()` silently measured the footer's links,
  60  | // not the header's, which is why the subsequent `nav.getByRole("link",
  61  | // { name })` for an F9 item never found anything. Fixed by resolving the
  62  | // landmark the phone UI actually gates the item set behind: open the
  63  | // hamburger and scope to `MobileMenuPanel`'s own aria-label ("Menu"/
  64  | // "Menú"/"Menu") on narrow viewports, or `DesktopNav`'s ("Main"/
  65  | // "Principal") on wide ones — never an unqualified `.first()`. These
  66  | // labels and the button's own name (`header-actions.tsx`'s `openMenu`/
  67  | // `menuLabel` keys) are hardcoded here, matching this file's own
  68  | // NAV_ITEM_NAMES precedent, because e2e specs never import `src/` (they
  69  | // test the built static export as a black box, not the source).
  70  | const OPEN_MENU_BUTTON_NAME: Record<(typeof LOCALES)[number], string> = {
  71  |   en: "Open menu",
  72  |   es: "Abrir menú",
  73  |   pt: "Abrir menu",
  74  | };
  75  | const MOBILE_NAV_LABEL: Record<(typeof LOCALES)[number], string> = { en: "Menu", es: "Menú", pt: "Menu" };
  76  | const DESKTOP_NAV_LABEL: Record<(typeof LOCALES)[number], string> = { en: "Main", es: "Principal", pt: "Principal" };
  77  | 
  78  | function localeUrl(locale: string, path: string): string {
  79  |   // next.config.ts has no trailingSlash: "/en" (not "/en/") is the root,
  80  |   // "/en/foo" a nested page — see src/i18n/locales.ts's localePath comment.
  81  |   return path === "/" ? `/${locale}` : `/${locale}${path}`;
  82  | }
  83  | 
  84  | for (const locale of LOCALES) {
  85  |   test.describe(`public shell (${locale})`, () => {
  86  |     for (const path of PUBLIC_PATHS) {
  87  |       test(`${path}: header shows the exact F9 item set`, async ({ page }) => {
> 88  |         await page.goto(localeUrl(locale, path));
      |                    ^ Error: page.goto: Protocol error (Page.navigate): Cannot navigate to invalid URL
  89  |         // The landing's header (docs/design/pages/Main.dc.html) swaps the nav
  90  |         // for a menu button at 820 px and below; this project's "phone"
  91  |         // viewport (390px) is below it, "desktop" (1440px) above.
  92  |         const isNarrow = (page.viewportSize()?.width ?? 0) <= 820;
  93  |         if (isNarrow) {
  94  |           // The item set lives behind the menu button at 820px and below (the
  95  |           // landing's menu panel only mounts once it is open) — open it so
  96  |           // this test measures what a phone user actually sees.
  97  |           // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  98  |           await page.getByRole("button", { name: OPEN_MENU_BUTTON_NAME[locale] }).click();
  99  |         }
  100 |         const nav = page.getByRole("navigation", {
  101 |           // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  102 |           name: isNarrow ? MOBILE_NAV_LABEL[locale] : DESKTOP_NAV_LABEL[locale],
  103 |         });
  104 |         // eslint-disable-next-line security/detect-object-injection -- locale: (typeof LOCALES)[number] is a closed three-member union, never external input.
  105 |         for (const name of NAV_ITEM_NAMES[locale]) {
  106 |           await expect(nav.getByRole("link", { name })).toBeVisible();
  107 |         }
  108 |       });
  109 |     }
  110 |   });
  111 | }
  112 | 
  113 | test("the landing page is readable with JavaScript disabled (NFR-010)", async ({ browser }) => {
  114 |   const context = await browser.newContext({ javaScriptEnabled: false });
  115 |   const page = await context.newPage();
  116 |   await page.goto("/en");
  117 |   await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  118 |   await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
  119 |   // Review cycle 1 item 1: with JS off, LocaleMenu never hydrates over its
  120 |   // Suspense fallback, so the fallback IS the language control. Prove it
  121 |   // is actually there and usable, not just that *some* header renders.
  122 |   await expect(page.getByRole("navigation", { name: "Language" })).toBeVisible();
  123 |   await expect(page.getByRole("link", { name: "Español" })).toBeVisible();
  124 |   await context.close();
  125 | });
  126 | 
  127 | test("the footer sits at the bottom of the viewport on a short page, with no vertical page scroll", async ({
  128 |   page,
  129 | }) => {
  130 |   // A tall viewport stands in for "a deliberately short page" (T033):
  131 |   // WP02's fixtures/ are not in this lane to build a real short fixture
  132 |   // from, but the flex-column wrapper in (public)/layout.tsx must behave
  133 |   // the same way regardless of which page is short, so this still
  134 |   // exercises the real mechanism. 8000px clears the measured content
  135 |   // height of every locale (about 7.3k px at 390 after the 0.6 landing) with
  136 |   // margin, so the viewport — not the content — sets scrollHeight here.
  137 |   await page.setViewportSize({ width: 390, height: 8000 });
  138 |   await page.goto("/en");
  139 |   const scrollHeight = await page.evaluate(() => document.documentElement.scrollHeight);
  140 |   const clientHeight = await page.evaluate(() => document.documentElement.clientHeight);
  141 |   // No page-level vertical scrollbar: the document is exactly as tall as
  142 |   // its content plus the viewport fill, never taller.
  143 |   expect(scrollHeight).toBeLessThanOrEqual(clientHeight + 1);
  144 |   const footerBottom = await page.locator("footer").evaluate((el) => el.getBoundingClientRect().bottom);
  145 |   expect(Math.abs(footerBottom - 8000)).toBeLessThan(2);
  146 | });
  147 | 
  148 | // NFR-005: nothing on the landing moves while it loads and hydrates. The server-rendered header has
  149 | // to be laid out like the hydrated one (one row), or `main` jumps when the buttons fold up (CLS 0.184
  150 | // on a phone before the header was rebuilt). Runs in both projects, so at 390 and at 1440.
  151 | test("the landing's layout does not shift while it loads", async ({ page }) => {
  152 |   // Scripts arrive late, so the server-rendered page is painted first and hydrates after: a
  153 |   // header laid out differently before hydration then shows as a shift (a fast local load can
  154 |   // hydrate before the first paint and hide it).
  155 |   await page.route("**/*.js", async (route) => {
  156 |     await new Promise((resolve) => setTimeout(resolve, 800));
  157 |     await route.continue();
  158 |   });
  159 |   await page.goto("/en");
  160 |   await page.waitForLoadState("networkidle");
  161 |   // `buffered: true` replays every shift since navigation; the observer is created after hydration.
  162 |   const shift = await page.evaluate(
  163 |     () =>
  164 |       new Promise<number>((resolve) => {
  165 |         let total = 0;
  166 |         new PerformanceObserver((list) => {
  167 |           for (const entry of list.getEntries()) {
  168 |             const { hadRecentInput, value } = entry as PerformanceEntry & { hadRecentInput: boolean; value: number };
  169 |             if (!hadRecentInput) total += value;
  170 |           }
  171 |         }).observe({ type: "layout-shift", buffered: true });
  172 |         setTimeout(() => {
  173 |           resolve(total);
  174 |         }, 1000);
  175 |       }),
  176 |   );
  177 |   expect(shift).toBeLessThan(0.01);
  178 | });
  179 | 
```