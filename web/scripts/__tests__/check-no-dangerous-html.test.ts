// Runs the real check-no-dangerous-html CLI against fixture trees (as a
// black box, via child_process) rather than importing its internals —
// same reason as check-colors.test.ts: Node's native TypeScript runner
// requires relative imports to carry an explicit ".ts" extension, which
// `tsc --noEmit` then rejects without `allowImportingTsExtensions`.
import { spawnSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-no-dangerous-html.ts");
const fixturesDir = resolve(testDir, "fixtures");

function runCheck(fixtureName: string): { status: number | null; stderr: string } {
  const dir = join(fixturesDir, fixtureName, "src");
  const result = spawnSync(process.execPath, [scriptPath, dir], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

describe("check-no-dangerous-html", () => {
  it("passes a file that only mentions dangerouslySetInnerHTML in a comment (positive control)", () => {
    const { status, stderr } = runCheck("dangerous-html-clean");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
  });

  it("detects a real dangerouslySetInnerHTML prop usage, naming the file and line", () => {
    const { status, stderr } = runCheck("dangerous-html-violation");
    expect(status).toBe(1);
    expect(stderr).toMatch(/page\.tsx:4:\d+ dangerouslySetInnerHTML=/);
  });

  it("passes the real web/src tree (no CLI argument, the default path a plain `npm run check:no-dangerous-html` takes)", () => {
    const result = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
    expect(result.status, `expected a clean exit, got stderr:\n${result.stderr}`).toBe(0);
  });
});
