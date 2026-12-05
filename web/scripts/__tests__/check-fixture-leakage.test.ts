// Runs the real check-fixture-leakage CLI against fixture trees as a
// black box (spawnSync) — same pattern as check-no-job-text.test.ts and
// for the same reason (see that file's header): Node's native
// TypeScript runner needs an explicit ".ts" extension on relative
// imports, which tsc --noEmit then rejects without an option this work
// package does not own.
//
// This is layer 2's test: a closed-set membership check against
// `/data-sample`'s real company names and derived source hosts, not a
// classifier — see check-fixture-leakage.ts's header for why that
// distinction is the whole point.
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-fixture-leakage.ts");
const fixturesDir = resolve(testDir, "fixtures");

function run(fixtureName: string): { status: number | null; stderr: string } {
  const dir = resolve(fixturesDir, fixtureName);
  const result = spawnSync(process.execPath, [scriptPath, dir], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

describe("check-fixture-leakage", () => {
  it("passes a clean build that only uses the web fixture's own invented company names", () => {
    const { status, stderr } = run("fixture-leakage-clean");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
  });

  it("does not false-positive on 'Northwind Labs' merely sharing a word with data-sample's 'Northwind Software'", () => {
    const { stderr } = run("fixture-leakage-clean");
    expect(stderr).not.toMatch(/data-sample company string ".*" found/);
  });

  it("FAILS when a data-sample company string reaches a public page", () => {
    const { status, stderr } = run("fixture-leakage-violation");
    expect(status).toBe(1);
    expect(stderr).toMatch(/mexico\.html/);
    expect(stderr).toMatch(/data-sample company string "Northwind Software" found/);
  });

  it("FAILS when a link to a configured source host reaches a public page", () => {
    const { status, stderr } = run("fixture-leakage-violation");
    expect(status).toBe(1);
    expect(stderr).toMatch(/configured source host "greenhouse\.io" found/);
  });

  it("FAILS when a link to a Teamtailor company's own career-site host reaches a public page", () => {
    const { status, stderr } = run("fixture-leakage-custom-domain");
    expect(status).toBe(1);
    expect(stderr).toMatch(/configured source host "careers\.ceiba-studio\.example" found/);
  });

  it("fails when the directory does not exist", () => {
    const { status, stderr } = run("does-not-exist");
    expect(status).toBe(1);
    expect(stderr).toMatch(/scanned 0 files/);
  });

  it("fails when the directory exists but has nothing to scan", () => {
    const { status, stderr } = run("empty-directory");
    expect(status).toBe(1);
    expect(stderr).toMatch(/scanned 0 files/);
  });
});
