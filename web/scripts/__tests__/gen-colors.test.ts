// Runs the real gen-colors CLI (as a black box, via child_process — see
// check-colors.test.ts for why) against the repo's own colors.css, then
// checks the regenerated src/styles/colors.generated.ts by text match
// rather than importing it (same ".ts" extension import issue).
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const testDir = dirname(fileURLToPath(import.meta.url));
const scriptPath = resolve(testDir, "../gen-colors.ts");
const generatedPath = resolve(testDir, "../../src/styles/colors.generated.ts");

void test("the dark palette is extracted from .dark, not :root", () => {
  const result = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
  assert.equal(result.status, 0, `gen-colors.ts failed:\n${result.stderr}`);

  const generated = readFileSync(generatedPath, "utf8");
  const lightBlock = generated.slice(generated.indexOf("lightColors"), generated.indexOf("darkColors"));
  const darkBlock = generated.slice(generated.indexOf("darkColors"));

  // The known light-vs-dark value for --color-bg (colors.css lines 13/38).
  assert.match(darkBlock, /"color-bg":\s*"#0e1116"/);
  assert.match(lightBlock, /"color-bg":\s*"#fbfaf7"/);

  // The regression this bug produced: a generator that silently returns the
  // light palette twice. Asserting one value is not enough — assert the two
  // blocks actually differ.
  assert.notEqual(lightBlock, darkBlock);
});
