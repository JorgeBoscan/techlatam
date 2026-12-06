import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it, vi } from "vitest";

import fixture from "../../../fixtures/coverage.json";
import { coverage } from "./coverage-source";

function statsFile(content: unknown): string {
  const path = join(mkdtempSync(join(tmpdir(), "coverage-stats-")), "coverage.json");
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- a temp dir this test just created
  writeFileSync(path, JSON.stringify(content));
  return path;
}

const real = {
  version: 1,
  generated: "2026-12-05",
  total_open_jobs: 3,
  boards: [{ key: "getonbrd", open_jobs: 1 }],
  companies: [{ name: "A Real Company", open_jobs: 2 }],
};

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("coverage() picks the file the page is built from", () => {
  it("reads COVERAGE_STATS_FILE (cmd/stats output) when it is set", () => {
    vi.stubEnv("COVERAGE_STATS_FILE", statsFile(real));
    vi.stubEnv("DEPLOY_BUILD", "1");
    const c = coverage();
    expect(c.companies.map((x) => x.name)).toEqual(["A Real Company"]);
    expect(c.generated).toBe("2026-12-05");
  });

  it("fails a deploy build that has no stats file, instead of shipping the invented fixture", () => {
    vi.stubEnv("COVERAGE_STATS_FILE", "");
    vi.stubEnv("DEPLOY_BUILD", "1");
    expect(() => coverage()).toThrow(/COVERAGE_STATS_FILE/);
  });

  it("fails when the stats file is missing or invalid", () => {
    vi.stubEnv("COVERAGE_STATS_FILE", join(tmpdir(), "no-such-coverage.json"));
    expect(() => coverage()).toThrow();
    vi.stubEnv("COVERAGE_STATS_FILE", statsFile({ ...real, companies: [{ name: "X", open_jobs: 0 }] }));
    expect(() => coverage()).toThrow();
  });

  it("uses the fixture in local and test builds (no DEPLOY_BUILD, no stats file)", () => {
    vi.stubEnv("COVERAGE_STATS_FILE", "");
    vi.stubEnv("DEPLOY_BUILD", "");
    expect(coverage().companies[0]?.name).toBe(fixture.companies[0]?.name);
  });
});
