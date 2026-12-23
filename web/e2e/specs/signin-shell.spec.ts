// Sign-in + signed-in shell e2e (T058/T061). Review cycle 1, item 2: this
// spec was in WP12's own create_intent/owned_files but was never written.
// "`make e2e` has no playwright.config.* in this lane" is not a reason to
// omit it — WP07 shipped `public-shell.spec.ts` under the same constraint,
// for later consolidation; same precedent applies here.
//
// Self-contained by design, like WP07's spec: no import from
// `web/e2e/routes.ts` or `web/e2e/helpers/`, which are WP02's owned_files
// on lane-b and unreachable from this lane until consolidation.
//
// Scoped to what exists in this lane: `/{locale}/sign-in`. No `(app)` page
// exists yet (WP13 onward each own their own `(app)/<route>/page.tsx`), so
// the tab-bar/header half of the signed-in shell has nothing real to visit
// — left for consolidation to add (desktop header vs. phone tab bar at the
// viewports below, `aria-current` on the active tab only, the two
// navigation landmarks' distinct accessible names from review cycle 1,
// item 3) rather than faked against a probe route, the same honesty
// `(app)/layout.test.ts`'s own comment shows.
import { expect, test } from "@playwright/test";

const LOCALES = ["en", "es", "pt"] as const;
const VIEWPORTS: readonly { readonly width: number; readonly height: number; readonly label: string }[] = [
  { width: 360, height: 640, label: "360x640" },
  { width: 390, height: 844, label: "390x844" },
];

function signInUrl(locale: string): string {
  return `/${locale}/sign-in`;
}

for (const locale of LOCALES) {
  test.describe(`sign-in (${locale})`, () => {
    for (const viewport of VIEWPORTS) {
      test(`${viewport.label}: no horizontal page scroll, Google button is a real 44px target`, async ({ page }) => {
        await page.setViewportSize(viewport);
        await page.goto(signInUrl(locale));

        const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
        const clientWidth = await page.evaluate(() => document.documentElement.clientWidth);
        expect(scrollWidth).toBeLessThanOrEqual(clientWidth);

        const googleButton = page.getByRole("link", { name: /google/i });
        await expect(googleButton).toBeVisible();
        const box = await googleButton.boundingBox();
        expect(box).not.toBeNull();
        expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
        expect(box?.width ?? 0).toBeGreaterThanOrEqual(44);
      });
    }

    test("the Google mark is present and unaltered", async ({ page }) => {
      await page.goto(signInUrl(locale));
      const mark = page.locator("img[src='/third-party/google/google-g.svg']");
      await expect(mark).toBeVisible();
    });

    test(
      "is usable with JavaScript disabled (NFR-010): a real, clickable Continue-with-Google link",
      { tag: "@js-off-desktop" },
      async ({ browser }) => {
        const context = await browser.newContext({ javaScriptEnabled: false });
        const page = await context.newPage();
        await page.goto(signInUrl(locale));
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        const googleButton = page.getByRole("link", { name: /google/i });
        await expect(googleButton).toBeVisible();
        expect(await googleButton.getAttribute("href")).toBe(`/${locale}/today`);
        // Followed before hydration it cannot mark the sign-in, so it is not the hydrated link tests wait for.
        expect(await googleButton.getAttribute("data-signs-in")).toBeNull();
        await context.close();
      },
    );
  });
}
