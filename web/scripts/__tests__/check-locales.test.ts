// Runs the real check-locales CLI against fixture directories (as a
// black box, via child_process) — see check-colors.test.ts for why.
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-locales.ts");
const fixturesDir = resolve(testDir, "fixtures");

function runCheckLocales(fixtureName: string): { status: number | null; stderr: string } {
  const result = spawnSync(process.execPath, [scriptPath, resolve(fixturesDir, fixtureName)], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

describe("check-locales", () => {
  it("passes three locales with identical namespaced key sets (positive control)", () => {
    const { status, stderr } = runCheckLocales("locales-clean");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
  });

  it("reports a key missing from pt, present in en and es", () => {
    const { status, stderr } = runCheckLocales("locales-missing");
    expect(status).toBe(1);
    expect(stderr).toMatch(/"common\.onlyInEnEs" is missing from pt \(present in en\)/);
    expect(stderr).toMatch(/"common\.onlyInEnEs" is missing from pt \(present in es\)/);
  });

  it("reports a key missing from en (and es) when it's only present in pt — the positive control a one-directional check gets wrong", () => {
    const { status, stderr } = runCheckLocales("locales-extra");
    expect(status).toBe(1);
    expect(stderr).toMatch(/"common\.onlyInPt" is missing from en \(present in pt\)/);
    expect(stderr).toMatch(/"common\.onlyInPt" is missing from es \(present in pt\)/);
  });

  it("reports a namespace file missing entirely from one locale", () => {
    const { status, stderr } = runCheckLocales("locales-namespace-missing");
    expect(status).toBe(1);
    expect(stderr).toMatch(/namespace "extra" is missing entirely from pt \(present in: en, es\)/);
  });
});
