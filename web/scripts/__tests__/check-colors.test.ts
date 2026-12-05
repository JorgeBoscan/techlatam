// Runs the real check-colors CLI against fixture trees (as a black box,
// via child_process) rather than importing its internals: Node's native
// TypeScript runner requires relative imports to carry an explicit ".ts"
// extension, which `tsc --noEmit` then rejects without
// `allowImportingTsExtensions` — a tsconfig.json option this work package
// does not own. Spawning the CLI sidesteps that conflict entirely.
import { spawnSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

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

describe("check-colors", () => {
  it("passes a clean fixture using only var(--color-…) and currentColor (positive control)", () => {
    const { status, stderr } = runCheckColors("colors-clean");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
  });

  it("detects a hex literal in a TSX string and an SVG fill", () => {
    const { status, stderr } = runCheckColors("colors-violation");
    expect(status).toBe(1);
    expect(stderr).toMatch(/page\.tsx.*hex color/);
    expect(stderr).toMatch(/icon\.svg.*hex color/);
  });

  it("exempts the brand favicon (public/favicon.svg) and nothing else: the real tree is clean, a copy elsewhere is not", () => {
    const real = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
    expect(real.status, real.stderr).toBe(0);
    // `icon.svg` in the violation fixture has the same kind of literals but a different name: still found.
    expect(runCheckColors("colors-violation").stderr).toMatch(/icon\.svg.*hex color/);
  });
});
