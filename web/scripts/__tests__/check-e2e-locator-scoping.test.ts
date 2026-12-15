// Runs the real check-e2e-locator-scoping CLI against fixture trees (as
// a black box, via child_process), same pattern and reason as
// check-no-dangerous-html.test.ts.
import { spawnSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-e2e-locator-scoping.ts");
const fixturesDir = resolve(testDir, "fixtures");

function runCheck(fixtureName: string): { status: number | null; stderr: string } {
  const dir = join(fixturesDir, fixtureName, "specs");
  const result = spawnSync(process.execPath, [scriptPath, dir], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

describe("check-e2e-locator-scoping", () => {
  it("finds no suppressor on a dialog-scoped getByLabel (positive control)", () => {
    const { stderr } = runCheck("locator-scoping-clean");
    expect(stderr).not.toMatch(/SUPPRESSOR/);
  });

  it("flags .first() chained directly on a getByRole call, naming the file and line", () => {
    const { stderr } = runCheck("locator-scoping-violation");
    expect(stderr).toMatch(/violation\.spec\.ts:11:\d+ SUPPRESSOR.*getByRole\("navigation"\)\.first\(\)/);
  });

  it("flags .nth() on a variable bound earlier to a getByRole call (the split-statement shape)", () => {
    const { stderr } = runCheck("locator-scoping-violation");
    expect(stderr).toMatch(/violation\.spec\.ts:15:\d+ SUPPRESSOR.*cards\.nth\(1\)/);
  });

  it('flags page.getByRole("dialog") as unscoped, but not the dialog-scoped getByLabel chained on it', () => {
    const { stderr } = runCheck("locator-scoping-clean");
    expect(stderr).toMatch(/clean\.spec\.ts:8:\d+ UNSCOPED.*getByRole\("dialog"\)/);
    expect(stderr).not.toMatch(/dialog\.getByLabel/);
  });

  it("exits 0 (informational, not a hard gate — see this script's own header comment)", () => {
    const { status } = runCheck("locator-scoping-violation");
    expect(status).toBe(0);
  });

  it("runs clean against the real web/e2e/specs tree with the current, reviewed finding count (no CLI argument)", () => {
    const result = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
    expect(result.status).toBe(0);
    // Not zero: this mission's own run-5 report reads and verdicts every
    // current hit (see docs/DECISIONS.md). A count assertion, not a
    // content one, so this is a tripwire for a NEW hit landing
    // unreviewed, not a lock on today's exact file/line set.
    const suppressorHits = result.stderr.split("\n").filter((line) => line.includes("SUPPRESSOR")).length;
    // 15: v0-20 added today.spec.ts "desktop card", which reads the first article on purpose (the ranked list's top card).
    // v0-42 added ai-run.spec.ts "AI link on Today", which reads the last article on purpose (the link sits below the last card on a phone).
    // v1-10 added ai-run.spec.ts "AI list", which reads the last list item on purpose (the appended "Not ranked by the AI" job).
    expect(suppressorHits).toBe(15);
  });
});
