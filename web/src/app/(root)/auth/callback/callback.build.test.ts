import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { beforeAll, describe, expect, it } from "vitest";

/**
 * The static export must contain the page Cognito sends the browser back to. Like not-found.build.test.ts, it reads
 * the artifact that ships, so `npm run build` has to have produced `out/` first (`make test` does that).
 */
const BUILT = join(import.meta.dirname, "..", "..", "..", "..", "..", "out", "auth", "callback.html");

// FR-008: without a build there is nothing to read, so the suite is skipped and says why (`make test` always builds first).
describe.skipIf(!existsSync(BUILT))("out/auth/callback.html (static export artifact; needs `npm run build`)", () => {
  let html = "";
  beforeAll(() => {
    html = readFileSync(BUILT, "utf-8");
  });

  it("exists and renders the signing-in message before any script runs", () => {
    expect(html).toContain("Signing you in");
  });

  it("is kept out of search results", () => {
    expect(html).toMatch(/<meta name="robots" content="noindex/);
  });
});
