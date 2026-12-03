#!/usr/bin/env node
// Enforces control 9 of the mission's absence-control audit (WP23 T102):
// no `dangerouslySetInnerHTML` anywhere in web/src (web/AGENTS.md "Job
// text is untrusted: render it as text only; never use
// `dangerouslySetInnerHTML`"). Before this script, the control was true
// only by convention — three files explain in a comment or test
// description that they avoid it, and a grep found zero real usages, but
// nothing enforced it. Exits non-zero, naming file, line and column, on
// the first violation found (and reports every one).
//
// A SOURCE scan, not a build-output scan like check-no-job-text.ts/
// check-search-surface.ts: `dangerouslySetInnerHTML` is a React prop name
// that disappears at build time (it becomes the raw HTML it injects, not
// the string "dangerouslySetInnerHTML"), so scanning `out/` the way those
// two do would never see it. check-colors.ts/check-locales.ts are this
// script's real siblings — both scan web/src/** too — which is why this
// check is wired into `npm run lint` alongside them, not into the
// `npm run build` chain.
//
// Matches only the real JSX-attribute/object-property shape —
// `dangerouslySetInnerHTML` immediately followed by `=` (JSX,
// `dangerouslySetInnerHTML={{ __html: ... }}`) or `:` (an object
// literal built the same shape, e.g. spread into a prop) — never a bare
// mention. The three files that only explain in a comment or a test
// description that they avoid it (`components/seo/json-ld.tsx`,
// `components/seo/json-ld.test.tsx`, `app/[locale]/(public)/legal/
// markdown.ts`, `app/[locale]/(public)/country/companies-card.tsx`) have
// no `=`/`:` immediately after the word anywhere in the file, so they
// stay clean; a real usage always does, because that is the only syntax
// React accepts for the prop.

import { globSync, readFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const webRoot = resolve(scriptDir, "..");

const USAGE_RE = /dangerouslySetInnerHTML\s*[=:]/g;

export interface DangerousHtmlFinding {
  file: string;
  line: number;
  column: number;
  match: string;
}

function listFiles(dir: string): string[] {
  return [...globSync("**/*.{ts,tsx}", { cwd: dir })].map((f) => join(dir, f));
}

function scanFile(filePath: string): Omit<DangerousHtmlFinding, "file">[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- filePath comes only from our own glob walk under src/, never external input
  const text = readFileSync(filePath, "utf8");
  const lines = text.split("\n");
  const findings: Omit<DangerousHtmlFinding, "file">[] = [];
  for (let i = 0; i < lines.length; i++) {
    const line = lines.at(i);
    if (line === undefined) {
      continue;
    }
    for (const m of line.matchAll(USAGE_RE)) {
      findings.push({ line: i + 1, column: m.index + 1, match: m[0].trim() });
    }
  }
  return findings;
}

/** Scans `srcDir` for real (non-comment, non-prose) `dangerouslySetInnerHTML` usage. */
export function findDangerousHtmlUsages(srcDir: string): DangerousHtmlFinding[] {
  const findings: DangerousHtmlFinding[] = [];
  for (const file of listFiles(srcDir)) {
    for (const finding of scanFile(file)) {
      findings.push({ file, ...finding });
    }
  }
  return findings;
}

// Accepts an optional `<srcDir>` override (relative to webRoot) so the
// test suite can point the real CLI at a fixture tree as a black box,
// matching check-colors.ts's own pattern (see that file's header comment
// for why: Node's native TS runner needs explicit ".ts" import
// extensions that `tsc --noEmit` then rejects).
function main(): void {
  const [srcArg] = process.argv.slice(2);
  const srcDir = srcArg === undefined ? join(webRoot, "src") : resolve(webRoot, srcArg);
  const findings = findDangerousHtmlUsages(srcDir);

  for (const finding of findings) {
    const rel = relative(webRoot, finding.file);
    console.error(`${rel}:${String(finding.line)}:${String(finding.column)} ${finding.match}`);
  }

  if (findings.length > 0) {
    console.error(
      `\ncheck:no-dangerous-html found ${String(findings.length)} dangerouslySetInnerHTML usage(s) in web/src.`,
    );
    process.exit(1);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
