// Proves the two ESLint rules eslint.config.mjs adds for this mission
// actually fire, rather than merely existing (FR-054, C-004). Both rules'
// positive-control fixtures live under scripts/__tests__/fixtures/, which
// is excluded from `npm run lint` (see eslint.config.mjs's top-level
// ignores) so a real build never sees them. These tests spawn the real
// `eslint` CLI directly on one fixture file at a time with `--no-ignore`
// to bypass that exclusion, as a black box — the same reasoning
// check-colors.test.ts gives for spawning check-colors.ts directly.
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const webRoot = resolve(testDir, "../..");
const eslintBin = resolve(webRoot, "node_modules/.bin/eslint");

function runEslint(relativeFixturePath: string): { status: number | null; stdout: string } {
  const result = spawnSync(eslintBin, ["--no-ignore", relativeFixturePath], {
    cwd: webRoot,
    encoding: "utf8",
  });
  return { status: result.status, stdout: result.stdout };
}

describe("the colour-literal ESLint rule (FR-054)", () => {
  it("fails a planted hex literal in a TS string", () => {
    const { status, stdout } = runEslint("scripts/__tests__/fixtures/colors-violation/src/eslint-rule.ts");
    expect(status, `expected a lint failure, got:\n${stdout}`).toBe(1);
    expect(stdout).toMatch(/no-restricted-syntax/);
  });

  it("passes a var(--color-…) reference (positive control)", () => {
    const { status, stdout } = runEslint("scripts/__tests__/fixtures/colors-clean/src/eslint-rule.ts");
    expect(status, `expected a clean exit, got:\n${stdout}`).toBe(0);
  });
});

describe("the public/signed-in import boundary ESLint rule (C-004)", () => {
  it("fails a public-tree file importing the job query hook", () => {
    const { status, stdout } = runEslint(
      "scripts/__tests__/fixtures/boundary-violation/src/app/[locale]/(public)/page.tsx",
    );
    expect(status, `expected a lint failure, got:\n${stdout}`).toBe(1);
    expect(stdout).toMatch(/no-restricted-imports/);
  });

  it("passes the same import from a signed-in path (positive control)", () => {
    const { status, stdout } = runEslint(
      "scripts/__tests__/fixtures/boundary-violation/src/app/[locale]/(app)/page.tsx",
    );
    expect(status, `expected a clean exit, got:\n${stdout}`).toBe(0);
  });
});
