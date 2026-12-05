#!/usr/bin/env node
// Scans web/src/** and web/public/**/*.svg for color literals outside
// src/styles/colors.css (web/AGENTS.md: "it's the only file that may
// contain a color value"). Exits non-zero, naming file, line and the
// offending text, on the first violation found (and reports every one).
//
// Allowed exceptions: public/third-party/google/ (Google's "G" mark keeps
// its official colors per web/AGENTS.md) and public/favicon.svg (fixed brand art).

import { globSync, readFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const webRoot = resolve(scriptDir, "..");

const NAMED_COLORS = [
  "black",
  "white",
  "red",
  "green",
  "blue",
  "yellow",
  "orange",
  "purple",
  "pink",
  "gray",
  "grey",
  "cyan",
  "magenta",
  "brown",
  // Not included: "transparent" and "currentColor" are CSS-wide keywords,
  // not color names (web/AGENTS.md explicitly tells SVGs to use
  // `currentColor` or a variable instead of a literal).
];

const COLOR_FUNCTIONS = ["rgb", "rgba", "hsl", "hsla", "hwb", "lab", "lch", "oklab", "oklch", "color-mix", "color"];

interface ColorPattern {
  name: string;
  re: RegExp;
}

const PATTERNS: ColorPattern[] = [
  { name: "hex color", re: /#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})\b/g },
  {
    name: "color function",
    // eslint-disable-next-line security/detect-non-literal-regexp -- built from the fixed COLOR_FUNCTIONS list above, not external input
    re: new RegExp(`\\b(?:${COLOR_FUNCTIONS.join("|")})\\(`, "gi"),
  },
  {
    name: "named color",
    // eslint-disable-next-line security/detect-non-literal-regexp -- built from the fixed NAMED_COLORS list above, not external input
    re: new RegExp(`(?<![\\w-])(?:${NAMED_COLORS.join("|")})(?![\\w-])`, "gi"),
  },
  {
    name: "Tailwind arbitrary color class",
    re: /\b(?:bg|text|border|fill|stroke|ring|outline|shadow|from|via|to)-\[(?:#|rgb|rgba|hsl|hsla|oklch|oklab)[^\]]*\]/gi,
  },
];

// Note: there is no separate "inline style with color" pattern. A literal
// color inside a `style={{ ... }}` prop is still plain text in the file,
// so the hex/function/named-color patterns above already catch it; a
// dedicated pattern would also misfire on legitimate `var(--color-…)`
// usage inside an inline style, which must stay allowed.

export interface ColorFinding {
  file: string;
  line: number;
  column: number;
  match: string;
  kind: string;
}

function listFiles(dir: string): string[] {
  return [...globSync("**/*.{ts,tsx,js,jsx,css,svg}", { cwd: dir })].map((f) => join(dir, f));
}

function scanFile(filePath: string): Omit<ColorFinding, "file">[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- filePath comes only from our own glob walk under src/ and public/, never external input
  const text = readFileSync(filePath, "utf8");
  const lines = text.split("\n");
  const findings: Omit<ColorFinding, "file">[] = [];
  for (const { name, re } of PATTERNS) {
    for (let i = 0; i < lines.length; i++) {
      const line = lines.at(i);
      if (line === undefined) {
        continue;
      }
      for (const m of line.matchAll(re)) {
        findings.push({ line: i + 1, column: m.index + 1, match: m[0], kind: name });
      }
    }
  }
  return findings;
}

/**
 * Scans `srcDir` and `publicDir` for color literals outside
 * `exemptFiles` (absolute paths) and `exemptDir` (an absolute directory
 * prefix, e.g. the third-party Google mark folder).
 */
export function findColorViolations(
  srcDir: string,
  publicDir: string,
  exemptFiles: Set<string>,
  exemptDir: string,
): ColorFinding[] {
  const candidates = [...listFiles(srcDir), ...listFiles(publicDir)].filter(
    (f) => !exemptFiles.has(f) && !f.startsWith(exemptDir),
  );
  const findings: ColorFinding[] = [];
  for (const file of candidates) {
    for (const finding of scanFile(file)) {
      findings.push({ file, ...finding });
    }
  }
  return findings;
}

// Accepts optional `<srcDir> <publicDir>` overrides (relative to webRoot) so
// the test suite can point the real CLI at fixture trees as a black box,
// instead of importing internals — Node's native TS runner requires an
// explicit ".ts" extension on relative imports, which `tsc --noEmit`
// then rejects without `allowImportingTsExtensions` (a tsconfig.json this
// work package does not own). Spawning the CLI avoids that conflict.
function main(): void {
  const [srcArg, publicArg] = process.argv.slice(2);
  const srcDir = srcArg === undefined ? join(webRoot, "src") : resolve(webRoot, srcArg);
  const publicDir = publicArg === undefined ? join(webRoot, "public") : resolve(webRoot, publicArg);
  const exemptFiles = new Set([
    join(webRoot, "src/styles/colors.css"),
    join(webRoot, "src/styles/colors.generated.ts"),
    // Fixed brand art: the favicon's colors must not change with the theme (docs/design/icons.md). Only this file.
    join(webRoot, "public/favicon.svg"),
  ]);
  const exemptDir = join(webRoot, "public/third-party/google");
  const findings = findColorViolations(srcDir, publicDir, exemptFiles, exemptDir);

  for (const finding of findings) {
    const rel = relative(webRoot, finding.file);
    console.error(`${rel}:${String(finding.line)}:${String(finding.column)} [${finding.kind}] ${finding.match}`);
  }

  if (findings.length > 0) {
    console.error(`\ncheck:colors found ${String(findings.length)} color literal(s) outside colors.css.`);
    process.exit(1);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
