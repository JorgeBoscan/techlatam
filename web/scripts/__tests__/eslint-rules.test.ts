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

// Each test here spawns the real `eslint` CLI, which takes ~10s for this file
// in isolation and longer under parallel CI load — comfortably past vitest's
// 5000ms default. That default produced a TestTimeoutError that has been
// rediscovered and relabelled "flaky" repeatedly; it is arithmetic, not
// flakiness, so the timeout matches what the work actually costs rather than
// being retried until it passes.
const ESLINT_SPAWN_TIMEOUT_MS = 60_000;

describe("the colour-literal ESLint rule (FR-054)", () => {
  it(
    "fails a planted hex literal in a TS string",
    () => {
      const { status, stdout } = runEslint("scripts/__tests__/fixtures/colors-violation/src/eslint-rule.ts");
      expect(status, `expected a lint failure, got:\n${stdout}`).toBe(1);
      expect(stdout).toMatch(/no-restricted-syntax/);
    },
    ESLINT_SPAWN_TIMEOUT_MS,
  );

  it(
    "passes a var(--color-…) reference (positive control)",
    () => {
      const { status, stdout } = runEslint("scripts/__tests__/fixtures/colors-clean/src/eslint-rule.ts");
      expect(status, `expected a clean exit, got:\n${stdout}`).toBe(0);
    },
    ESLINT_SPAWN_TIMEOUT_MS,
  );
});

describe("the public/signed-in import boundary ESLint rule (C-004)", () => {
  it(
    "fails a public-tree file importing the job query hook",
    () => {
      const { status, stdout } = runEslint(
        "scripts/__tests__/fixtures/boundary-violation/src/app/[locale]/(public)/page.tsx",
      );
      expect(status, `expected a lint failure, got:\n${stdout}`).toBe(1);
      expect(stdout).toMatch(/no-restricted-imports/);
    },
    ESLINT_SPAWN_TIMEOUT_MS,
  );

  it(
    "passes the same import from a signed-in path (positive control)",
    () => {
      const { status, stdout } = runEslint(
        "scripts/__tests__/fixtures/boundary-violation/src/app/[locale]/(app)/page.tsx",
      );
      expect(status, `expected a clean exit, got:\n${stdout}`).toBe(0);
    },
    ESLINT_SPAWN_TIMEOUT_MS,
  );
});
