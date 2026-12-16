// v1-23 FR-004 / NFR-001: the signed-in header lays out once. Signed in (the e2e build's in-memory stand-in API
// resolves a session for a stored refresh token), Today, Settings and one public page are loaded with scripts arriving
// late, so the server-rendered page is painted first and hydrates after; any layout shift whose moved nodes sit inside
// the header is a header shift. Same measuring as public-shell.spec.ts's NFR-005 check, on the signed-in header.
import { expect, test } from "@playwright/test";

const PAGES = ["/en/today", "/en/settings", "/en/sources"];

interface HeaderShift {
  readonly header: number;
  readonly headerSources: string[];
}

interface LayoutShiftEntry extends PerformanceEntry {
  readonly hadRecentInput: boolean;
  readonly value: number;
  readonly sources: readonly { node: Node | null; previousRect: DOMRectReadOnly; currentRect: DOMRectReadOnly }[];
}

for (const path of PAGES) {
  test(`signed in, ${path}: the header does not shift while the page loads`, async ({ page }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem("techlatam.refresh_token", "e2e-refresh-token");
    });
    await page.route("**/*.js", async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 800));
      await route.continue();
    });
    await page.goto(path);
    await page.waitForLoadState("networkidle");
    // The signed-in header is the one on screen (its avatar menu is in the markup at every width).
    await expect(page.locator('header button[aria-label$="Account menu"]')).toHaveCount(1);
    const shift = await page.evaluate(
      () =>
        new Promise<HeaderShift>((resolve) => {
          const found: HeaderShift = { header: 0, headerSources: [] };
          new PerformanceObserver((list) => {
            for (const entry of list.getEntries() as unknown as LayoutShiftEntry[]) {
              if (entry.hadRecentInput) continue;
              const inHeader = entry.sources.filter(
                (source) => source.node && document.querySelector("header")?.contains(source.node),
              );
              if (inHeader.length === 0) continue;
              (found as { header: number }).header += entry.value;
              for (const source of inHeader) {
                found.headerSources.push(
                  `at ${String(Math.round(entry.startTime))} ms ${(source.node as Element).outerHTML.slice(0, 60)} x ${String(source.previousRect.x)}->${String(source.currentRect.x)} w ${String(source.previousRect.width)}->${String(source.currentRect.width)} value ${String(entry.value)}`,
                );
              }
            }
          }).observe({ type: "layout-shift", buffered: true });
          setTimeout(() => {
            resolve(found);
          }, 1000);
        }),
    );
    test.info().annotations.push({ type: "header-shift", description: String(shift.header) });
    expect(shift.header, shift.headerSources.join("\n")).toBe(0);
  });
}
