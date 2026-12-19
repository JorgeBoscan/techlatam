import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { beforeAll, describe, expect, it } from "vitest";

/**
 * Guards the artifact that actually ships (T041, FR-013, review cycle 2
 * finding 1): a cold, JavaScript-disabled hit on an unknown path gets
 * exactly one static document, `out/404.html`, produced at
 * `next build` time. Nothing else in the suite reads it —
 * `[locale]/not-found.test.tsx` renders the component directly (mocking
 * `usePathname`), which proves the component's own locale logic but
 * never proves this file (`src/app/global-not-found.tsx`) exists to
 * make Next use that component as the export-wide 404 boundary, instead
 * of Next's own unlocalized built-in fallback ("This page could not be
 * found", no shell, no way back — what shipped before this file did).
 *
 * Review cycle 2, finding 2: the three checks below ("ships the real
 * public shell, not a bare document") were added *because* the text
 * checks above them passed against an unstyled, lang-less document —
 * proof that substring checks alone cannot catch a missing shell.
 * Witnessed failing/passing on each, by temporarily commenting out
 * `global-not-found.tsx`'s `import "@/styles/globals.css"` (stylesheet
 * assertion), its `<html lang=...>` (lang assertion) and its
 * `<script src="/theme-init.js" />` (theme-init assertion), rebuilding,
 * and confirming the matching assertion failed while the other two
 * still passed; reverted and confirmed all three passing again.
 *
 * Requires `npm run build` to have already produced `out/`; the CI
 * `web` job always runs build before test, in that order, in the same
 * job (`.github/workflows/ci.yml`).
 */
const BUILT = join(import.meta.dirname, "..", "..", "out", "404.html");

// FR-008: without a build there is nothing to read, so the suite is skipped and says why (`make test` always builds first).
describe.skipIf(!existsSync(BUILT))("out/404.html (static export artifact; needs `npm run build`)", () => {
  let html = "";
  beforeAll(() => {
    html = readFileSync(BUILT, "utf-8");
  });

  it("ships the localized 404 shell, not Next's unlocalized built-in fallback", () => {
    expect(html).not.toContain("This page could not be found");
    expect(html).toContain("Error 404");
    expect(html).toContain("This page does not exist");
  });

  it("has a way back and links to the other public pages", () => {
    expect(html).toContain("Go home");
    expect(html).toContain(">Sources<");
    expect(html).toContain("How it works");
    expect(html).toContain(">FAQ<");
  });

  it("includes the public footer shell", () => {
    expect(html).toContain("No trackers");
  });

  // Review cycle 2, finding 1/2: the checks above are text-substring
  // checks and stayed passing against a document with no stylesheet, no
  // theme-init and no `lang` — these three assert the shell actually
  // ships, not just the strings inside it.
  it("ships the real public shell: a stylesheet link, not a bare document", () => {
    expect(html).toMatch(/<link rel="stylesheet"[^>]*>/);
  });

  it("ships theme-init.js so the dark/light theme applies before first paint", () => {
    expect(html).toMatch(/<script src="\/theme-init\.js"/);
  });

  it("declares a document language, not a bare <html>", () => {
    expect(html).toMatch(/<html lang="[a-zA-Z-]+"/);
  });
});
