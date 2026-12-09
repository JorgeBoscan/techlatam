// Proves scan-build-output.ts actually fires, the same non-vacuity rule
// T007's fixtures follow. Runs the real CLI as a black box via
// child_process, as web/scripts/__tests__/check-locales.test.ts already
// does for the same reason (an explicit relative ".ts" import specifier
// satisfies Node's ESM loader but not tsc's "bundler" moduleResolution —
// see that file's comment). Run with `node --test` (Makefile's `e2e`
// target), not Vitest: web/vitest.config.ts deliberately excludes this
// runner's test files.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "scan-build-output.ts");
const fixturesDir = resolve(testDir, "../fixtures/build-output");

function runScan(fixtureName: string): { status: number | null; stderr: string } {
  const result = spawnSync(process.execPath, [scriptPath, resolve(fixturesDir, fixtureName)], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

void test('a planted <script src="https://example.com/x.js"> fails the external-origin scan', () => {
  const { status, stderr } = runScan("external-origin");
  assert.equal(status, 1);
  assert.match(stderr, /index\.html: external origin "https:\/\/example\.com\/x\.js"/);
  // The preconnect hint is also an external origin (T104 edge case) and must be reported too.
  assert.match(stderr, /external origin "https:\/\/fonts\.googleapis\.com"/);
  // The bare-string `@import` form (no `url(...)`) is the most common way a Google Font arrives.
  assert.match(stderr, /external origin "https:\/\/fonts\.googleapis\.com\/css2\?family=Inter"/);
  // `new Worker("…")` loads a script from a URL exactly like fetch/import do.
  assert.match(stderr, /external origin "https:\/\/evil\.example\.com\/worker\.js"/);
});

void test("a clean export (relative and data: URLs only) passes the scan", () => {
  const { status, stderr } = runScan("clean");
  assert.equal(status, 0, `expected a clean exit, got stderr:\n${stderr}`);
});

// WP23 FIX 1: scan-build-output.ts used to flag every absolute URL,
// including the site's own canonical/hreflang links that NFR-005 requires
// to be absolute (210 false positives on a real build). These two cases
// mutation-prove both directions of the fix in the same run: the site's
// own origin (derived from its own <link rel="canonical">, never
// hardcoded) must pass, and a genuine third party must still fail.
void test("the site's own origin, derived from its canonical link, passes — but a real third party in the same file still fails", () => {
  const { status, stderr } = runScan("own-origin");
  assert.equal(status, 1);
  assert.doesNotMatch(stderr, /example\.techlatam\.test/);
  assert.match(stderr, /external origin "https:\/\/genuinely-external\.example\.com\/evil\.js"/);
});

void test("an export where every absolute URL is the site's own canonical origin passes with zero violations", () => {
  const { status, stderr } = runScan("own-origin-clean");
  assert.equal(status, 0, `expected a clean exit, got stderr:\n${stderr}`);
});

// v0-28: an <a>/<area> href is navigation, not a load (NFR-005), so it passes; every load beside it still fails.
void test("an external <a href> or <area href> passes the external-origin scan", () => {
  const { status, stderr } = runScan("external-anchor");
  assert.equal(status, 0, `expected a clean exit, got stderr:\n${stderr}`);
});

void test("an external <link rel=stylesheet>, <link rel=icon> and <img src> each fail, beside an allowed anchor", () => {
  const { status, stderr } = runScan("external-link-loads");
  assert.equal(status, 1);
  assert.match(stderr, /external origin "https:\/\/styles\.example\.com\/site\.css"/);
  assert.match(stderr, /external origin "https:\/\/icons\.example\.com\/favicon\.ico"/);
  assert.match(stderr, /external origin "https:\/\/images\.example\.com\/x\.png"/);
  assert.doesNotMatch(stderr, /anchor\.example\.com/);
});

void test("a planted middleware-manifest.json fails the server-runtime scan", () => {
  const { status, stderr } = runScan("server-runtime-leak");
  assert.equal(status, 1);
  assert.match(stderr, /middleware-manifest\.json.*server-runtime artifact/);
});

// T017: after the move step nothing executable may stay inline. These
// fixtures prove the scan fails on each shape, and passes on the two data
// types it must leave alone (the brief's "must catch" list).
void test("only JSON data scripts inline, plus text that merely mentions onclick= or javascript:, passes", () => {
  const { status, stderr } = runScan("inline-data-only");
  assert.equal(status, 0, `expected a clean exit, got stderr:\n${stderr}`);
});

for (const [fixture, detail] of [
  ["inline-plain", /index\.html: executable inline script/],
  ["inline-module", /index\.html: executable inline script of type "module"/],
  ["inline-importmap", /index\.html: executable inline script of type "importmap"/],
  ["inline-handler", /index\.html: inline event handler "onclick"/],
  ["inline-javascript-link", /index\.html: javascript: URL in "href"/],
] as const) {
  void test(`${fixture} fails the inline-executable scan`, () => {
    const { status, stderr } = runScan(fixture);
    assert.equal(status, 1);
    assert.match(stderr, detail);
  });
}
