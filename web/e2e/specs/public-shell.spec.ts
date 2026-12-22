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

test(
  "the landing page is readable with JavaScript disabled (NFR-010)",
  { tag: "@js-off-desktop" },
  async ({ browser }) => {
    // 1440 px, where the bar would hold the language button: with JS off it must not be exposed (it would do nothing).
    const context = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 1440, height: 900 } });
    const page = await context.newPage();
    await page.goto("/en");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
    // With JS off the footer's <noscript> links ARE the language control (v1-30). Prove they are there and usable, and
    // that the hydrated button (kept in the bar only so its box is the same with and without JS) is hidden from everyone.
    const language = page.getByRole("contentinfo").getByRole("navigation", { name: "Language" });
    await expect(language).toBeVisible();
    await expect(language.getByRole("link")).toHaveText(["English", "Español", "Português"]);
    await expect(page.getByRole("button", { name: /Language/ })).toHaveCount(0);
    await context.close();
  },
);

// v1-23 FR-001/FR-003: with JavaScript off the theme toggle and the phone menu button can do nothing, so they are
// hidden and cannot take focus. v1-29 FR-003: and they take no space (`tl-needs-js-collapse`), so Sign in moves to the
// bar's end; the logo and Sign in keep their row, size and height.
const JS_OFF_VIEWPORTS = [
  { width: 390, height: 844 },
  { width: 1440, height: 900 },
] as const;

for (const path of ["/en", "/en/sources"]) {
  for (const viewport of JS_OFF_VIEWPORTS) {
    test(
      `with JavaScript off, ${path} at ${String(viewport.width)} px hides the dead buttons and keeps the bar's boxes`,
      // The phone width is about the menu button (phone project), the wide one about the language and theme bar (desktop).
      { tag: viewport.width <= 640 ? "@js-off-phone" : "@js-off-desktop" },
      async ({ browser }) => {
        const barBoxes = async (javaScriptEnabled: boolean) => {
          const context = await browser.newContext({ javaScriptEnabled, viewport });
          const page = await context.newPage();
          await page.goto(path);
          const parts = {
            logo: page.locator("header").getByRole("link", { name: "techlatam home" }),
            // v1-27: the signed-in header is in the page too (hidden), so the includeHidden queries are scoped to the
            // public header, the one a visitor with no session (or with JavaScript off) sees.
            theme: page
              .locator("header.tl-when-out")
              .getByRole("button", { name: "Switch light or dark theme", includeHidden: true }),
            signIn: page.getByRole("link", { name: "Sign in" }),
            menu: page.locator("header.tl-when-out").getByRole("button", { name: "Open menu", includeHidden: true }),
          };
          // `includeHidden`: a hidden control is still in the page with a box, which is what is compared.
          const boxOf = async (part: typeof parts.logo) => part.boundingBox();
          const boxes = {
            logo: await boxOf(parts.logo),
            theme: await boxOf(parts.theme),
            signIn: await boxOf(parts.signIn),
            menu: await boxOf(parts.menu),
          };
          if (!javaScriptEnabled) {
            await expect(parts.theme).toBeHidden();
            await expect(parts.menu).toBeHidden();
            // Not focusable: walk the whole tab order; neither control ever has focus.
            for (let press = 0; press < 12; press += 1) {
              await page.keyboard.press("Tab");
              await expect(parts.theme).not.toBeFocused();
              await expect(parts.menu).not.toBeFocused();
            }
          } else if (viewport.width <= 640) {
            await expect(parts.menu).toBeVisible();
          }
          await expect(parts.theme)[javaScriptEnabled ? "toBeVisible" : "toBeHidden"]();
          await context.close();
          return boxes;
        };
        const on = await barBoxes(true);
        const off = await barBoxes(false);
        // The controls that need scripts have no box at all without them (v1-29); the logo and Sign in keep their row.
        expect(on.theme, "theme box with JS on").toBeTruthy();
        expect(off.theme, "theme box with JS off").toBeNull();
        expect(Boolean(on.menu), "menu box with JS on").toBe(viewport.width <= 640);
        expect(off.menu, "menu box with JS off").toBeNull();
        for (const key of ["logo", "signIn"] as const) {
          // eslint-disable-next-line security/detect-object-injection -- key is one of the two literals above.
          const [a, b] = [on[key], off[key]];
          expect(Boolean(a), `${key} box with JS on`).toBe(Boolean(b));
          if (a && b) {
            // Sign in sits further right (x) once the dead boxes beside it are gone; nothing else about it changes.
            for (const edge of key === "logo"
              ? (["x", "y", "width", "height"] as const)
              : (["y", "width", "height"] as const)) {
              // eslint-disable-next-line security/detect-object-injection -- edge is one of the four literals above.
              expect(Math.abs(a[edge] - b[edge]), `${key}.${edge}`).toBeLessThanOrEqual(1);
            }
          }
        }
      },
    );
  }
}

// v1-30 FR-001, FR-002: with JavaScript off no language link is in the header (so the bar stays the render's one row),
// and the same three links are in the footer, each a 44 px target, the current language marked, no sideways scroll.
for (const path of ["/en", "/en/sources"]) {
  for (const viewport of JS_OFF_VIEWPORTS) {
    test(
      `with JavaScript off, ${path} at ${String(viewport.width)} px has the language links in the footer, not the header`,
      { tag: viewport.width <= 640 ? "@js-off-phone" : "@js-off-desktop" },
      async ({ browser }) => {
        const context = await browser.newContext({ javaScriptEnabled: false, viewport });
        const page = await context.newPage();
        await page.goto(path);
        // CSS locators: no role query can prove an element is absent from a subtree the visitor never sees.
        await expect(page.locator('header nav[aria-label="Language"]')).toHaveCount(0);
        await expect(page.locator("header").getByText("Português")).toHaveCount(0);
        const language = page.locator("footer").getByRole("navigation", { name: "Language" });
        await expect(language.getByRole("link")).toHaveText(["English", "Español", "Português"]);
        expect(await language.getByRole("link").evaluateAll((all) => all.map((a) => a.getAttribute("href")))).toEqual(
          path === "/en" ? ["/en", "/es", "/pt"] : ["/en/sources", "/es/sources", "/pt/sources"],
        );
        await expect(language.locator('a[aria-current="true"]')).toHaveText(["English"]);
        for (const link of await language.getByRole("link").all()) {
          expect((await link.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
        }
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(viewport.width);
        const header = page.locator("header.tl-when-out");
        const height = (await header.boundingBox())?.height ?? 0;
        if (viewport.width > 640) {
          // The render's bar: 72 px of content plus the 1 px line.
          expect(height, "header height with JS off").toBeGreaterThanOrEqual(72);
          expect(height, "header height with JS off").toBeLessThanOrEqual(73);
        } else {
          // Maintainer, 2026-12-17: a phone keeps the nav fallback row (the menu button is out of reach without
          // scripts), so its header is two rows: the bar, then that row (its 8 px padding, and the 1 px line).
          const bar = (await header.locator("> div").first().boundingBox())?.height ?? 0;
          const row = (await header.getByRole("navigation", { name: "Menu" }).boundingBox())?.height ?? 0;
          expect(row, "the nav fallback row is there").toBeGreaterThanOrEqual(44);
          expect(
            Math.abs(height - (bar + row + 8 + 1)),
            `header ${String(height)} = bar ${String(bar)} + row ${String(row)}`,
          ).toBeLessThanOrEqual(2);
        }
        await context.close();
      },
    );
  }
}

// v1-23 FR-002: on a phone the header nav lives behind the menu button, so with JavaScript off the same four links
// are plain links in the header's <noscript> row (landing: 820 px breakpoint, other pages: 640 px).
const NOSCRIPT_NAV: Record<string, readonly string[]> = {
  "/en": ["/en#how", "/en#countries", "/en#ai", "/en#faq"],
  "/en/sources": ["/en#how", "/en/countries", "/en/connect", "/en#faq"],
};

for (const [path, hrefs] of Object.entries(NOSCRIPT_NAV)) {
  test(
    `with JavaScript off, ${path} at 390 px shows the four nav links, not at 1440 px, and 360 px does not scroll`,
    { tag: "@js-off-phone" },
    async ({ browser }) => {
      const phone = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 360, height: 800 } });
      const page = await phone.newPage();
      await page.goto(path);
      await page.setViewportSize({ width: 390, height: 844 });
      const nav = page.getByRole("navigation", { name: "Menu" });
      const links = nav.getByRole("link");
      await expect(links).toHaveText(["How it works", "Countries", "Connect your AI", "FAQ"]);
      expect(await links.evaluateAll((all) => all.map((link) => link.getAttribute("href")))).toEqual(hrefs);
      for (const link of await links.all()) {
        await expect(link).toBeVisible();
        expect((await link.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      }
      // The language links stay, at every width, in the footer (v1-30).
      await expect(
        page.getByRole("contentinfo").getByRole("navigation", { name: "Language" }).getByRole("link"),
      ).toHaveCount(3);
      await page.setViewportSize({ width: 360, height: 800 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
      await phone.close();

      const desktop = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 1440, height: 900 } });
      const wide = await desktop.newPage();
      await wide.goto(path);
      await expect(wide.getByRole("navigation", { name: "Menu" })).toHaveCount(0);
      await desktop.close();
    },
  );
}

// v1-23 FR-005, and the risk that a locale navigation drops the `data-js` mark (the toggle would vanish with JS on).
test("choosing another language keeps the hash, and the theme toggle is still shown after it", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/en#countries");
  await page.getByRole("button", { name: "English — Language" }).click();
  await page.getByRole("option", { name: "Español" }).click();
  await expect(page).toHaveURL(/\/es#countries$/);
  await expect(page.getByRole("button", { name: "Cambiar entre tema claro y oscuro" })).toBeVisible();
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

// NFR-005: nothing on a public page moves while it loads and hydrates, and the shared header never moves at all. The
// server-rendered header has to be laid out like the hydrated one, or the nav jumps when the language control swaps in
// (CLS 0.184 on a phone before the header was rebuilt; 0.002 at 1440 px from the language links until v1-22). Runs in both
// projects, so at 390 and at 1440, on the landing, the countries list and one country page, in both colour schemes.
const SHIFT_PAGES = ["/en", "/en/countries", "/en/tech-jobs/mexico", "/en/tech-jobs/mexico/design"];

interface Shifts {
  readonly total: number;
  readonly header: number;
  readonly headerSources: string[];
}

for (const scheme of ["light", "dark"] as const) {
  for (const path of SHIFT_PAGES) {
    test(`the layout does not shift while ${path} loads (${scheme}), and the header not at all`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      // Scripts arrive late, so the server-rendered page is painted first and hydrates after: a
      // header laid out differently before hydration then shows as a shift (a fast local load can
      // hydrate before the first paint and hide it).
      await page.route("**/*.js", async (route) => {
        await new Promise((resolve) => setTimeout(resolve, 800));
        await route.continue();
      });
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      // `buffered: true` replays every shift since navigation; the observer is created after hydration. An entry counts
      // for the header when any node it moved is inside it.
      const shift = await page.evaluate(
        () =>
          new Promise<Shifts>((resolve) => {
            const found = { total: 0, header: 0, headerSources: [] as string[] };
            const parsedAt = (performance.getEntriesByType("navigation")[0] as PerformanceNavigationTiming)
              .domContentLoadedEventStart;
            new PerformanceObserver((list) => {
              for (const entry of list.getEntries() as unknown as LayoutShiftEntry[]) {
                if (entry.hadRecentInput) continue;
                found.total += entry.value;
                // While the HTML is still being parsed the browser may paint a header that is only partly there (its last
                // children not read yet) and then add them: a shift of the parser's own making (about 6% of loads,
                // the same on the unchanged code), not of hydration, and no layout can avoid it. Hydration comes later,
                // when the delayed scripts arrive. So the header share below covers hydration only; a header shift
                // before DOMContentLoaded (a late font or style) is counted only in the page-wide total.
                if (entry.startTime < parsedAt) continue;
                const inHeader = entry.sources.filter(
                  (source) => source.node && document.querySelector("header")?.contains(source.node),
                );
                if (inHeader.length === 0) continue;
                found.header += entry.value;
                for (const source of inHeader) {
                  const from = source.previousRect;
                  const to = source.currentRect;
                  found.headerSources.push(
                    `at ${String(Math.round(entry.startTime))} ms ${(source.node as Element).outerHTML.slice(0, 60)} x ${String(from.x)}->${String(to.x)} w ${String(from.width)}->${String(to.width)}`,
                  );
                }
              }
            }).observe({ type: "layout-shift", buffered: true });
            setTimeout(() => {
              resolve(found);
            }, 1000);
          }),
      );
      expect(shift.header, shift.headerSources.join("\n")).toBe(0);
      expect(shift.total).toBeLessThan(0.01);
    });
  }
}

interface LayoutShiftEntry extends PerformanceEntry {
  readonly hadRecentInput: boolean;
  readonly value: number;
  readonly sources: readonly { node: Node | null; previousRect: DOMRectReadOnly; currentRect: DOMRectReadOnly }[];
}
