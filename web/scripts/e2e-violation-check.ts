#!/usr/bin/env node
// Review cycle 1, finding 3: T048 step 3 required the no-job-text
// scan's positive control to run "through the real fixture and the
// real build pipeline" — a scan-only fixture variant that injects a
// recognisable job title into a real field. This runs the real build
// (both scanner scripts, same as `npm run build`) against
// `fixtures/countries.violation.json` and asserts the whole pipeline
// fails on the planted violations.
//
// Review cycle 2, finding 3: the first version of this script did that
// by overwriting the real, git-tracked `fixtures/countries.json` in
// place and restoring it in a `finally` block. That is not signal-safe
// — `finally` never runs on an unhandled signal, and the window is a
// ~40 second `next build`, so an interrupt (ctrl-C, a CI job
// cancellation, `kill -9`) left the violation fixture committed as the
// real one, with only git to notice. This version never touches the
// tracked fixture at all: it reproduces the real `<repo>/{data-sample,
// web}` sibling layout inside a throwaway staging directory —
// `web/` copied (minus `node_modules`, `.next`, `out` and the
// TypeScript build cache, none of which `next build` needs, with
// `node_modules` symlinked back in instead of duplicated), plus a
// symlink to the real `data-sample/` (check-fixture-leakage.ts resolves
// it two levels up from its own script path, same as the real layout) —
// drops the violation fixture in only inside the `web/` copy, and
// builds there. If this process is killed at any point, the damage is
// a leftover, git-ignored temp directory — never a changed file under
// version control. That also removes the vitest race the previous
// version's header discussed (nothing shared is ever mutated), so the
// reasoning for keeping this out of `vitest` (still correct: see
// AGENTS.md's "not in WP09's owned_files" on `vitest.config.ts`) no
// longer depends on signal-safety, only on the pool-concurrency point.
//
// Runs both of `npm run build`'s check scripts, in the same order, so
// this is a true end-to-end proof of the whole pipeline, not of one
// script in isolation.
import { spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, rmSync, symlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const webDir = resolve(scriptDir, "..");
const repoRoot = resolve(webDir, "..");
const violationFixture = resolve(webDir, "fixtures/countries.violation.json");

// Runs package.json's `build` script's own steps directly, by absolute
// path, instead of `spawnSync("npm", ...)` — resolving a command
// through PATH is what `sonarjs/no-os-command-from-path` (this repo's
// zero-warnings lint) flags, and `node_modules/.bin` is this project's
// own lockfile-pinned binary, not an ambient PATH lookup.
function binPath(buildDir: string, name: string): string {
  return resolve(buildDir, "node_modules/.bin", name);
}

function copyProjectWithoutHeavyDirs(from: string, to: string): void {
  const skip = new Set(["node_modules", ".next", "out"]);
  cpSync(from, to, {
    recursive: true,
    filter: (src) => {
      const base = src.slice(from.length + 1).split("/")[0] ?? "";
      return !skip.has(base) && !src.endsWith("tsconfig.tsbuildinfo");
    },
  });
  // Symlinked, not copied: node_modules is hundreds of MB and the real
  // build never writes into it.
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- `from`/`to` are this script's own webDir/mkdtempSync-generated paths, never external input.
  symlinkSync(resolve(from, "node_modules"), join(to, "node_modules"));
}

function main(): void {
  const stagingRoot = mkdtempSync(join(tmpdir(), "techlatam-e2e-violation-"));
  const webCopy = join(stagingRoot, "web");
  try {
    copyProjectWithoutHeavyDirs(webDir, webCopy);
    cpSync(violationFixture, join(webCopy, "fixtures/countries.json"));
    // check-fixture-leakage.ts resolves `data-sample/` two levels up
    // from its own script path (the real `<repo>/web/scripts` → `<repo>`
    // layout) — reproduced here as a symlink, read-only reference, so
    // it keeps reading the one real `/data-sample` rather than a copy
    // that could drift from it.
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- repoRoot/stagingRoot are this script's own fixed/mkdtempSync-generated paths, never external input.
    symlinkSync(resolve(repoRoot, "data-sample"), join(stagingRoot, "data-sample"));
    // The build also reads the repository's `/schemas` and `/evals` (the type check, the Quality page); same idea.
    for (const dir of ["schemas", "evals"]) {
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- repoRoot/stagingRoot are this script's own fixed/mkdtempSync-generated paths, dir a literal above.
      symlinkSync(resolve(repoRoot, dir), join(stagingRoot, dir));
    }

    // `--webpack`, not the default Turbopack: Turbopack sandboxes a
    // build to files under its detected workspace root and refuses to
    // follow the symlinked `node_modules` out of the throwaway temp
    // copy ("files outside the workspace root are not compiled"),
    // which this isolated copy depends on by design (see
    // copyProjectWithoutHeavyDirs's comment). Webpack has no such
    // sandbox. This only affects this control script's isolated build,
    // never `npm run build`'s real one.
    const buildResult = spawnSync(binPath(webCopy, "next"), ["build", "--webpack"], {
      cwd: webCopy,
      encoding: "utf8",
    });
    const leakageResult = spawnSync(process.execPath, ["scripts/check-fixture-leakage.ts", "out"], {
      cwd: webCopy,
      encoding: "utf8",
    });
    const jobTextResult = spawnSync(process.execPath, ["scripts/check-no-job-text.ts", "out"], {
      cwd: webCopy,
      encoding: "utf8",
    });
    const output = `${buildResult.stdout}${buildResult.stderr}${leakageResult.stdout}${leakageResult.stderr}${jobTextResult.stdout}${jobTextResult.stderr}`;
    const checks: readonly [boolean, string][] = [
      [buildResult.status === 0, `expected \`next build\` itself to succeed, got exit ${String(buildResult.status)}`],
      [jobTextResult.status === 1, `expected check-no-job-text to fail (exit 1), got ${String(jobTextResult.status)}`],
      [
        output.includes("Senior Backend Developer"),
        "expected the planted role-family label violation in the output (a job title in role_families[legal].labels.en)",
      ],
      [output.includes("Staff Site Reliability Engineer"), "expected the planted company-name violation in the output"],
      [output.includes("job-title-shaped text found"), "expected check-no-job-text's shape detector's reason string"],
    ];
    const failed = checks.filter(([ok]) => !ok);
    if (failed.length > 0) {
      console.error("e2e-violation-check FAILED:");
      for (const [, message] of failed) {
        console.error(`  - ${message}`);
      }
      console.error(`\nfull output:\n${output}`);
      process.exitCode = 1;
      return;
    }
    console.error("e2e-violation-check passed: the real build fails end-to-end on the fixture-sourced plants.");
  } finally {
    // Best-effort: the temp directory is never version-controlled, so a
    // failure to clean it up here (including never reaching this line
    // at all, on an unhandled signal) leaves stray files in the OS temp
    // directory and nothing else — it cannot resurrect itself as "the"
    // fixture the way the old in-place swap could.
    rmSync(stagingRoot, { recursive: true, force: true });
  }
}

main();
