// Runs the real check-colors CLI against fixture trees (as a black box,
// via child_process) rather than importing its internals: Node's native
// TypeScript runner requires relative imports to carry an explicit ".ts"
// extension, which `tsc --noEmit` then rejects without
// `allowImportingTsExtensions` — a tsconfig.json option this work package
// does not own. Spawning the CLI sidesteps that conflict entirely.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-colors.ts");
const fixturesDir = resolve(testDir, "fixtures");

function runCheckColors(fixtureName: string): { status: number | null; stderr: string } {
  const dir = join(fixturesDir, fixtureName);
  const result = spawnSync(process.execPath, [scriptPath, join(dir, "src"), join(dir, "public")], {
    encoding: "utf8",
  });
  return { status: result.status, stderr: result.stderr };
}

void test("a clean fixture using only var(--color-…) and currentColor passes (positive control)", () => {
  const { status, stderr } = runCheckColors("colors-clean");
  assert.equal(status, 0, `expected a clean exit, got stderr:\n${stderr}`);
});

void test("a fixture with a hex literal in a TSX string and an SVG fill is detected", () => {
  const { status, stderr } = runCheckColors("colors-violation");
  assert.equal(status, 1);
  assert.match(stderr, /page\.tsx.*hex color/);
  assert.match(stderr, /icon\.svg.*hex color/);
});
