// v1-23 FR-004 / NFR-001: the signed-in header lays out once. Signed in (the e2e build's in-memory stand-in API
// resolves a session for a stored refresh token), Today, Settings and one public page are loaded with scripts arriving
// late, so the server-rendered page is painted first and hydrates after; any layout shift whose moved nodes sit inside
// the header is a header shift. Same measuring as public-shell.spec.ts's NFR-005 check, on the signed-in header.
// v1-26 FR-014: a node React replaces at hydration produces no layout-shift entry, so the second test per page
// measures the header's controls by box in the markup (before the scripts arrive) and after hydration.
import { expect, type Page, test } from "@playwright/test";

// /en/today and /en/settings build their header after sign-in is known, so its arrival is no shift; the test still
// fails when the header's controls move once it is on screen (v1-27: a 30 px shift of the logo or the account group
// injected after the header appears failed both pages at both widths).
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
    await expect(page.locator('header button[aria-haspopup="menu"]')).toHaveCount(1);
    const shift = await page.evaluate(
      () =>
        new Promise<HeaderShift>((resolve) => {
          const found: HeaderShift = { header: 0, headerSources: [] };
          new PerformanceObserver((list) => {
            for (const entry of list.getEntries() as unknown as LayoutShiftEntry[]) {
              if (entry.hadRecentInput) continue;
              // The visible header: a public page carries both variants (v1-27), one of them display:none.
              const header = Array.from(document.querySelectorAll("header")).find((h) => h.checkVisibility());
              const inHeader = entry.sources.filter((source) => source.node && header?.contains(source.node));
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

/** Every link and button of the header with a box, by its name, as `x, y, width, height`. */
async function headerBoxes(page: Page): Promise<Map<string, number[]>> {
  const found = await page.evaluate(() =>
    Array.from(document.querySelectorAll("header a, header button")).flatMap((control) => {
      const box = control.getBoundingClientRect();
      // The account button is named by its content (v1-32), which differs before and after hydration: key it by role.
      const name =
        control.getAttribute("aria-label") ??
        (control.getAttribute("aria-haspopup") === "menu" ? "Account menu" : control.textContent.trim());
      return box.width === 0 || name === "" ? [] : [[name, [box.x, box.y, box.width, box.height]] as const];
    }),
  );
  return new Map(found.map(([name, box]) => [name, [...box]]));
}

/** The controls (all, or the `only` names) the header has both in the markup and after hydration whose box moved by more than 1 px. */
function moved(before: Map<string, number[]>, after: Map<string, number[]>, only?: readonly string[]): string[] {
  return [...before].flatMap(([name, box]) => {
    const now = after.get(name);
    if (!now || (only && !only.includes(name))) return [];
    return box.some((value, i) => Math.abs(value - (now.at(i) ?? 0)) > 1)
      ? [`${name}: ${box.join(",")} -> ${now.join(",")}`]
      : [];
  });
}

/** Loads `path` signed in with scripts arriving late; the header's boxes in the markup, then after hydration. */
async function loadBoxes(
  page: Page,
  path: string,
): Promise<{ before: Map<string, number[]>; after: Map<string, number[]> }> {
  await page.addInitScript(() => {
    window.localStorage.setItem("techlatam.refresh_token", "e2e-refresh-token");
  });
  await page.route("**/*.js", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 800));
    await route.continue();
  });
  await page.goto(path, { waitUntil: "domcontentloaded" });
  const before = await headerBoxes(page);
  await page.waitForLoadState("networkidle");
  await expect(page.locator('header button[aria-haspopup="menu"]')).toHaveCount(1);
  return { before, after: await headerBoxes(page) };
}

// The signed-in app pages (/en/today, /en/settings) have no header in the markup (it is built after sign-in is known),
// so there is nothing to compare there: a full-set test on them would pass with zero boxes. Only a page whose markup
// has a header (the public shell, signed out) is measured, and it must have controls to compare.
// v1-27: a public page's markup carries both headers and shows the signed-in one from first paint, so the full set of
// controls keeps its place (before v1-27 Language and theme moved 32 px on desktop, 84 px on the phone).
const PAGES_WITH_MARKUP_HEADER = ["/en/sources"];

for (const path of PAGES_WITH_MARKUP_HEADER) {
  test(`signed in, ${path}: the header's controls keep their place from the markup to the hydrated page`, async ({
    page,
  }) => {
    const { before, after } = await loadBoxes(page, path);
    expect(before.has("techlatam home"), "the logo is in the markup").toBe(true);
    expect(before.size, "controls in the markup").toBeGreaterThan(1);
    expect(after.size, "controls after hydration").toBeGreaterThan(1);
    expect(moved(before, after), "header controls that moved").toEqual([]);
  });
}

test("signed in, /en/sources: the logo (and on a phone the menu button) keep their place from the markup to the hydrated page", async ({
  page,
}, testInfo) => {
  const must = testInfo.project.name === "phone" ? ["techlatam home", "Open menu"] : ["techlatam home"];
  const { before, after } = await loadBoxes(page, "/en/sources");
  for (const name of must) {
    expect(before.has(name), `${name} is in the markup`).toBe(true);
    expect(after.has(name), `${name} is in the hydrated header`).toBe(true);
  }
  expect(moved(before, after, must), "controls that moved").toEqual([]);
});
