// Review cycle 2's maintainer decision on `check-fixture-leakage.ts`
// (web/scripts/check-fixture-leakage.ts's header): `countries.json`'s
// own `top_companies[].name` values are invented for that fixture and
// must never collide with `/data-sample/settings/companies/*.yaml`'s real
// sample company names — if they did, the build-time leakage scan
// would (correctly) fail on them, indistinguishable from a real leak.
// This test asserts that, right now, they don't, so a future edit to
// either fixture that introduces a collision is caught here first,
// with a clear diagnosis, rather than only as a build failure with no
// explanation of why an invented name "leaked".
import { globSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import countriesData from "../../../fixtures/countries.json";

const testDir = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(testDir, "../../../..");
const companiesDir = resolve(repoRoot, "data-sample/settings/companies");

// No regex: a fixed literal prefix ("- name:") read by plain string
// matching, the same approach check-fixture-leakage.ts's own reader
// uses and for the same reason (sonarjs/super-linear-regex on a
// `\s*(.+)$` pattern).
function dataSampleCompanyNames(): readonly string[] {
  const names: string[] = [];
  for (const file of globSync("*.yaml", { cwd: companiesDir }).sort((a, b) => a.localeCompare(b))) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes from globbing the fixed data-sample folder, never external input.
    const raw = readFileSync(join(companiesDir, file), "utf8");
    for (const line of raw.split("\n")) {
      const trimmed = line.trim();
      if (trimmed.startsWith("- name:")) {
        names.push(trimmed.slice("- name:".length).trim());
      }
    }
  }
  return names;
}

describe("the web fixture's invented top_companies names vs. data-sample's real ones", () => {
  it("do not collide", () => {
    const sampleNames = dataSampleCompanyNames();
    expect(sampleNames.length).toBeGreaterThan(0);
    const fixtureNames = countriesData.countries.flatMap((c) => c.top_companies.map((tc) => tc.name));
    const collisions = fixtureNames.filter((name) => sampleNames.includes(name));
    expect(collisions, "an invented fixture company name exactly matches a data-sample one").toEqual([]);
  });
});
