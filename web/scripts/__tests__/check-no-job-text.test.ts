// Runs the real check-no-job-text CLI against fixture trees as a black
// box (spawnSync), the same pattern check-colors.test.ts uses and for
// the same reason: Node's native TypeScript runner needs an explicit
// ".ts" extension on relative imports, which tsc --noEmit then rejects
// without an option this work package does not own.
//
// This is T048's highest-weight test: the planted-title control must
// actually fail (not just "pass on an empty build"), and the
// complementary assertion must prove the scanner can find real
// job-shaped markup too — see this WP's handover note for the full
// failing-output transcript required by the review checklist.
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../check-no-job-text.ts");
const fixturesDir = resolve(testDir, "fixtures");

function run(fixtureName: string): { status: number | null; stderr: string } {
  const dir = resolve(fixturesDir, fixtureName);
  const result = spawnSync(process.execPath, [scriptPath, dir], { encoding: "utf8" });
  return { status: result.status, stderr: result.stderr };
}

describe("check-no-job-text", () => {
  it("passes a clean build with a company legitimately named like a job title (positive control)", () => {
    const { status, stderr } = run("job-text-clean");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
  });

  it("FAILS on the planted job-title marker, naming the file and the matched text", () => {
    const { status, stderr } = run("job-text-violation");
    expect(status).toBe(1);
    expect(stderr).toMatch(/mexico\.html/);
    expect(stderr).toMatch(/planted job-title marker found/);
    expect(stderr).toMatch(/Senior Widget Alignment Engineer/);
  });

  it("also finds real job-card markup, proving the detector is not blind to anything but the planted string", () => {
    const { stderr } = run("job-text-violation");
    expect(stderr).toMatch(/today\.html/);
    expect(stderr).toMatch(/job-card structural marker found/);
    expect(stderr).toMatch(/link to a job-detail-shaped path found/);
  });

  it("does not false-positive on a company name that merely looks like a job title", () => {
    const { stderr } = run("job-text-clean");
    expect(stderr).not.toMatch(/Engineering Partners/);
  });

  // Review cycle 1, finding 4: a scan that reads nothing must fail, not
  // pass vacuously (a renamed distDir, a reordered build, or a typo'd
  // path all used to turn this gate green).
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

  // Review cycle 1, finding 3: the old scanner's three detectors could
  // never fire on real pipeline output. These prove the new shape-based
  // detector catches realistic values a careless fixture producer could
  // ship — the exact three the reviewer planted against the real build
  // (see scripts/__tests__/e2e-violation.test.ts for that proof) — using
  // standalone fixtures here for a fast unit-level regression.
  it("catches a job title shaped like a role-family label, without the planted marker", () => {
    const { status, stderr } = run("job-shape-role-family-label");
    expect(status).toBe(1);
    expect(stderr).toMatch(/job-title-shaped text found/);
    expect(stderr).toMatch(/Senior Backend Developer/);
  });

  it("catches a job title shaped like a company name, without the planted marker", () => {
    const { status, stderr } = run("job-shape-company-name");
    expect(status).toBe(1);
    expect(stderr).toMatch(/job-title-shaped text found/);
    expect(stderr).toMatch(/Staff Site Reliability Engineer/);
  });

  it("catches a job title and posting URL hidden in prose, and the URL pattern fires even without quotes", () => {
    const { status, stderr } = run("job-shape-prose-url");
    expect(status).toBe(1);
    expect(stderr).toMatch(/job-title-shaped text found/);
    expect(stderr).toMatch(/link to a job-detail-shaped path found/);
  });

  // Review cycle 1, finding 5: the static export also publishes page
  // content as RSC .txt payloads and client JS chunks; a job-shaped
  // string reaching only one of those must still be caught.
  it("catches job-shaped text in a .txt RSC payload and a client JS chunk, not only .html", () => {
    const { status, stderr } = run("job-shape-txt-and-js");
    expect(status).toBe(1);
    expect(stderr).toMatch(/\.txt @/);
    expect(stderr).toMatch(/\.js @/);
  });

  // Near-miss set (review cycle 1's own instruction): none of these may
  // ever be flagged — each puts a job-sounding word next to a corporate
  // suffix or taxonomy label, the exact shape the trailing-capitalized-
  // word check exists to let through.
  // Includes, alongside cycle 1's near-misses: the real localized route
  // shapes (jobs/empleos/vagas follow a hyphen, never a slash, so the
  // broadened JOB_URL_PATTERN must still not fire on them) and review
  // cycle 2's two false-positive plants ("The Developer experience here
  // is strong.", "Our Chief Executive Officer said so.") — both matched
  // the old regex because the Title-Case run it captured could start
  // with a capitalized determiner/pronoun that is never part of a real
  // title; asserted by name here, not only via the aggregate exit-0
  // check, so a regression fails with a diagnosis.
  it("does not false-positive on the near-miss set: corporate-suffixed company names, role-family labels, internal routes, or ordinary prose", () => {
    const { status, stderr } = run("job-shape-near-miss");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
    expect(stderr).not.toMatch(/The Developer experience/);
    expect(stderr).not.toMatch(/Our Chief Executive Officer/);
  });

  // Review cycle 2, blind spot 4: JOB_URL_PATTERN used to know only
  // "/job/" and "/jobs/"; the reviewer's plants used three other
  // job-board-shaped path segments and all three passed.
  it("catches the broadened URL shapes the reviewer planted (/postings/, /vacancy/, /careers/)", () => {
    const { status, stderr } = run("job-shape-url-variants");
    expect(status).toBe(1);
    expect(stderr).toMatch(/\/postings\/4471/);
    expect(stderr).toMatch(/\/vacancy\/9/);
    expect(stderr).toMatch(/\/careers\/req-8812/);
  });

  // The allowlist (`JOB_TEXT_ALLOWLIST`): three shapes this site's own
  // output carries that are not job text — the Connect page's documented
  // `source` sample, the generated client's OpenAPI path templates, and
  // the onboarding placeholder's `profile.v1` example payload. Without
  // the table every one of these failed `npm run build`.
  it("passes the three allowlisted classes: the Connect sample URL, OpenAPI path templates, and the profile.v1 placeholder", () => {
    const { status, stderr } = run("job-text-allowlisted");
    expect(status, `expected a clean exit, got stderr:\n${stderr}`).toBe(0);
  });

  // The acceptance test for the allowlist, not for the scanner: each
  // entry is scoped to the pattern that makes its subject recognisable
  // and only applies where that pattern spans the flagged offset, so a
  // real leak in the same document — even on the same line — must still
  // fail. Exempting a file instead would turn this red.
  it("still FAILS on a real leak sitting beside the allowlisted strings", () => {
    const { status, stderr } = run("job-text-allowlisted-with-leak");
    expect(status).toBe(1);
    expect(stderr).toMatch(/Senior Engineer/);
    expect(stderr).toMatch(/boards\.greenhouse\.io/);
  });

  // The API templates are exact strings: the same paths with a concrete
  // id (or an extra segment) are job links and must still fail.
  it("still FAILS on concrete job API paths and links next to the allowlisted templates", () => {
    const { status, stderr } = run("job-text-concrete-api-paths");
    expect(status).toBe(1);
    expect(stderr).toMatch(/\/v1\/jobs\/123\/reports/);
    expect(stderr).toMatch(/\/v1\/jobs\/123\/apply-kit/);
    expect(stderr).toMatch(/\/en\/jobs\/123/);
  });
});
