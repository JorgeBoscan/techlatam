// Runs the real check-locales CLI against fixture directories (as a
// black box, via child_process) — see check-colors.test.ts for why.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-locales.ts");
const fixturesDir = resolve(testDir, "fixtures");

function runCheckLocales(fixtureName: string): { status: number | null; stderr: string } {
  const result = spawnSync(process.execPath, [scriptPath, resolve(fixturesDir, fixtureName)], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

void test("three identical locale files pass (positive control)", () => {
  const { status, stderr } = runCheckLocales("locales-clean");
  assert.equal(status, 0, `expected a clean exit, got stderr:\n${stderr}`);
});

void test("a key present only in en/es is reported missing from pt", () => {
  const { status, stderr } = runCheckLocales("locales-missing");
  assert.equal(status, 1);
  assert.match(stderr, /"common\.onlyInEn" is missing from pt\.json \(present in en\.json\)/);
});

void test("a key present only in pt is reported missing from en, the other direction", () => {
  const { status, stderr } = runCheckLocales("locales-extra");
  assert.equal(status, 1);
  assert.match(stderr, /"common\.onlyInPt" is missing from en\.json \(present in pt\.json\)/);
});
