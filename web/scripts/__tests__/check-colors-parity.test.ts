// colors.css (WP04) keeps the dark palette in two places: the `.dark`
// class (JS-driven) and the `@media (prefers-color-scheme: dark)` block
// (no-JS fallback, ARCHITECTURE §12). CSS gives no way to alias one rule
// body under two selectors, so the values are necessarily copied — this
// test is the guard that makes a future divergence fail `npm test`
// instead of shipping a stale no-JS dark theme.
//
// Reads colors.css directly rather than importing gen-colors.ts's
// internals (same ".ts" extension import issue as check-colors.test.ts
// and gen-colors.test.ts — see their comments) and extracts each
// block's `--name: value;` declarations with a small regex scoped to
// the block body, which is enough for this one assertion.
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const colorsCssPath = resolve(testDir, "../../src/styles/colors.css");

/** Parses `--name: value;` declarations out of a block body, one per line (mirrors gen-colors.ts's parseVars). */
function declarationsOf(blockBody: string): Record<string, string> {
  const vars: Record<string, string> = {};
  for (const rawLine of blockBody.split("\n")) {
    const line = rawLine.trim();
    if (!line.startsWith("--")) {
      continue;
    }
    const colonIndex = line.indexOf(":");
    if (colonIndex === -1) {
      continue;
    }
    const name = line.slice(2, colonIndex).trim();
    const value = line
      .slice(colonIndex + 1)
      .trim()
      .replace(/;$/, "");
    if (name !== "" && value !== "") {
      // eslint-disable-next-line security/detect-object-injection -- name is a CSS custom-property name parsed from this repo's own colors.css, never external input.
      vars[name] = value;
    }
  }
  return vars;
}

/** Extracts the body between a selector's first `{` and its matching `}`. */
function blockBody(css: string, selectorMarker: string): string {
  const start = css.indexOf(selectorMarker);
  if (start === -1) {
    throw new Error(`colors.css: could not find "${selectorMarker}"`);
  }
  const openBrace = css.indexOf("{", start);
  const closeBrace = css.indexOf("}", openBrace);
  return css.slice(openBrace + 1, closeBrace);
}

describe("colors.css dark-value parity", () => {
  it("keeps the @media no-JS fallback identical to .dark", () => {
    const css = readFileSync(colorsCssPath, "utf8");
    const dark = declarationsOf(blockBody(css, "\n.dark {"));
    const media = declarationsOf(blockBody(css, "@media (prefers-color-scheme: dark)"));

    expect(Object.keys(dark).length).toBeGreaterThan(0);
    expect(media).toEqual(dark);
  });
});
