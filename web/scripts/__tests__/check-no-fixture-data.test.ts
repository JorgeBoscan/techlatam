// Runs the check-no-fixture-data CLI as a black box (spawnSync), like the
// other build checks: a deploy build must never publish the invented
// names in web/fixtures/coverage.json (they are test data only).
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import countries from "../../fixtures/countries.json";
import fixture from "../../fixtures/coverage.json";

const scriptPath = resolve(dirname(fileURLToPath(import.meta.url)), "../check-no-fixture-data.ts");

function outDir(pages: Record<string, string>): string {
  const dir = mkdtempSync(join(tmpdir(), "no-fixture-data-"));
  for (const [path, html] of Object.entries(pages)) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- a temp dir this test just created
    mkdirSync(dirname(join(dir, path)), { recursive: true });
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- a temp dir this test just created
    writeFileSync(join(dir, path), html);
  }
  return dir;
}

function run(dir: string, deploy: boolean): { status: number | null; stderr: string; stdout: string } {
  const env = { ...process.env, DEPLOY_BUILD: deploy ? "1" : "" };
  const r = spawnSync(process.execPath, [scriptPath, dir], { encoding: "utf8", env });
  return { status: r.status, stderr: r.stderr, stdout: r.stdout };
}

const invented = fixture.companies[0]?.name ?? "the fixture has no company";

describe("check-no-fixture-data", () => {
  it("fails a deploy build whose pages contain an invented fixture company", () => {
    const dir = outDir({ "en/coverage.html": `<li>${invented}</li>` });
    const r = run(dir, true);
    expect(r.status).toBe(1);
    expect(r.stderr).toContain(invented);
    expect(r.stderr).toContain("en/coverage.html");
  });

  it("also catches the countries fixture's invented companies, in a client JS chunk too", () => {
    const name = countries.countries[0]?.top_companies[0]?.name ?? "the fixture has no top company";
    const dir = outDir({ "_next/static/chunks/abc.js": `var x={name:"${name}"}` });
    const r = run(dir, true);
    expect(r.status).toBe(1);
    expect(r.stderr).toContain(name);
    expect(r.stderr).toContain("_next/static/chunks/abc.js");
  });

  it("passes a deploy build with real names only", () => {
    const dir = outDir({ "en/coverage.html": "<li>A Real Company</li>", "es/coverage.html": "<p>x</p>" });
    expect(run(dir, true).status).toBe(0);
  });

  it("does nothing outside a deploy build (local and e2e builds use the fixture on purpose)", () => {
    const dir = outDir({ "en/coverage.html": `<li>${invented}</li>` });
    const r = run(dir, false);
    expect(r.status).toBe(0);
    expect(r.stdout).toContain("skipped");
  });
});
