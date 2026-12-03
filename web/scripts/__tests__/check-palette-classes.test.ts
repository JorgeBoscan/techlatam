// Runs the real check-palette-classes CLI against fixture trees (as a black
// box, via child_process) rather than importing its internals — same reason as
// check-no-dangerous-html.test.ts: Node's native TypeScript runner requires
// relative imports to carry an explicit ".ts" extension, which `tsc --noEmit`
// then rejects without `allowImportingTsExtensions`.
import { spawnSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-palette-classes.ts");
const fixturesDir = resolve(testDir, "fixtures");

function runCheck(fixtureName: string): { status: number | null; stderr: string } {
  const dir = join(fixturesDir, fixtureName, "src");
  const result = spawnSync(process.execPath, [scriptPath, dir], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

describe("check-palette-classes", () => {
  it("passes source that uses only this project's own tokens (positive control)", () => {
    const { status, stderr } = runCheck("palette-clean");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
  });

  it("detects `text-white`, which compiles to zero rules under `--color-*: initial`", () => {
    const { status, stderr } = runCheck("palette-violation");
    expect(status).toBe(1);
    expect(stderr).toContain("text-white");
    expect(stderr).toContain("page.tsx:4");
  });

  it("detects a prefixed palette class too, so a variant cannot smuggle one in", () => {
    const { stderr } = runCheck("palette-violation");
    expect(stderr).toContain("hover:bg-gray-200");
  });

  it("fails rather than passing vacuously when it scans nothing", () => {
    const result = spawnSync(process.execPath, [scriptPath, join(fixturesDir, "palette-clean", "nope")], {
      encoding: "utf8",
    });
    expect(result.status).toBe(1);
    expect(result.stderr).toContain("scanned 0 files");
  });
});
