#!/usr/bin/env node
// WP23 run 5, ITEM 2: run 3's audit grepped `e2e/specs/**` for unscoped
// `getByLabel`/`getByRole` (calls rooted directly on `page`, not on a
// narrower scoped locator) and concluded "no new unscoped-locator
// defect" — but that grep never ran again as code, so it could not catch
// the next instance of the SAME mechanism in a different shape:
// `public-shell.spec.ts:58`'s `page.getByRole("navigation").first()`.
//
// The mechanism in both cases is one property of Playwright's
// accessibility-tree-based locators (`getByRole`/`getByLabel`): a
// CSS-hidden-but-still-mounted duplicate (Tailwind's `hidden`, overridden
// only above a breakpoint — `DesktopNav`/`MobileMenuPanel` in
// `header-nav.tsx`, `filters-desktop.tsx`'s `hidden w-64 shrink-0
// md:block` aside, Next's own route announcer) makes the locator resolve
// to more than one element. An unscoped locator risks that and ANNOUNCES
// itself with a strict-mode violation (a hard failure, impossible to
// miss). `.first()`/`.last()`/`.nth()` on the SAME kind of locator
// SUPPRESSES that violation instead of fixing it — silently picking one
// of the duplicates, which can be the wrong one, or can mask the
// assertion into vacuity if both duplicates would satisfy it anyway. A
// grep that only hunts the symptom (an unscoped locator, which fails
// loudly) misses the thing that deletes the symptom (`.first()`, which
// fails silently) — this script flags both, so it does not repeat run
// 3's miss.
//
// This script only FINDS and REPORTS hits; it does not auto-classify
// them "legitimate" (a genuinely ordered collection where position is
// the thing under test, e.g. `cards.nth(i)` over a list of job cards) vs
// "suspect" (silencing a possible duplicate) — that needs the same
// per-site investigation ITEM 1 got, which belongs in the run's own
// report, not in a mechanical rule. Every hit is a candidate to look at,
// not a defect by itself.
//
// AST-based (TypeScript's own parser, already a pinned dependency — see
// tsconfig.json/package.json), not a line-oriented regex: these specs
// chain `.first()`/`.last()`/`.nth()` across multiple lines
// (`a11y.spec.ts:113-115`) and `getByRole`'s own `{ name: /regex/i }`
// argument can contain parentheses and alternation that a regex trying
// to track "which `.first()` follows which `getByRole(...)` call" would
// have to balance by hand. Parsing once and walking the real call-
// expression tree sidesteps both problems.
import { globSync, readFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import ts from "typescript";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const webRoot = resolve(scriptDir, "..");

const SCOPED_METHOD_NAMES = new Set(["getByRole", "getByLabel"]);
const SUPPRESSOR_METHOD_NAMES = new Set(["first", "last", "nth"]);

export interface LocatorScopingFinding {
  file: string;
  line: number;
  column: number;
  kind: "unscoped-page-locator" | "suppressor-on-role-or-label-locator";
  snippet: string;
}

function listSpecFiles(specsDir: string): string[] {
  return [...globSync("**/*.{ts,tsx}", { cwd: specsDir })].map((f) => join(specsDir, f));
}

/** `true` for a call expression shaped `<expr>.<name>(...)`. */
function isPropertyCall(node: ts.Node, name: string): node is ts.CallExpression {
  return (
    ts.isCallExpression(node) && ts.isPropertyAccessExpression(node.expression) && node.expression.name.text === name
  );
}

function positionOf(sourceFile: ts.SourceFile, pos: number): { line: number; column: number } {
  const { line, character } = sourceFile.getLineAndCharacterOfPosition(pos);
  return { line: line + 1, column: character + 1 };
}

function snippetOf(node: ts.Node): string {
  const text = node.getText();
  return text.length > 100 ? `${text.slice(0, 100)}...` : text;
}

/**
 * Names bound, anywhere in the file, straight to a `getByRole`/
 * `getByLabel` call (`const cards = page.getByRole("article")`) with no
 * suppressor already chained on the same statement — so a later,
 * separate `cards.first()`/`cards.nth(i)` (journey/v0-journey.spec.ts's
 * shape) is still caught, not just the single-expression chain.
 */
function collectRoleOrLabelBoundNames(sourceFile: ts.SourceFile): Set<string> {
  const names = new Set<string>();
  function visit(node: ts.Node): void {
    if (
      ts.isVariableDeclaration(node) &&
      ts.isIdentifier(node.name) &&
      node.initializer !== undefined &&
      ts.isCallExpression(node.initializer) &&
      ts.isPropertyAccessExpression(node.initializer.expression) &&
      SCOPED_METHOD_NAMES.has(node.initializer.expression.name.text)
    ) {
      names.add(node.name.text);
    }
    ts.forEachChild(node, visit);
  }
  visit(sourceFile);
  return names;
}

function isUnscopedPageLocator(node: ts.Node): node is ts.CallExpression {
  return (
    ts.isCallExpression(node) &&
    ts.isPropertyAccessExpression(node.expression) &&
    SCOPED_METHOD_NAMES.has(node.expression.name.text) &&
    ts.isIdentifier(node.expression.expression) &&
    node.expression.expression.text === "page"
  );
}

/**
 * `<anything>.getByRole(...).first()` (or `.last()`/`.nth(...)`), direct
 * chain or via a variable bound earlier straight to the `getByRole`/
 * `getByLabel` call (`roleOrLabelBoundNames`, journey/v0-journey.spec.ts's
 * shape) — the IMMEDIATE receiver of the suppressor call must itself
 * resolve to a `getByRole`/`getByLabel` call, on any object (`page.` or
 * an already-scoped locator); a suppressor further down the chain, after
 * a different method, is not this mechanism.
 */
function suppressedRoleOrLabelCall(node: ts.Node, roleOrLabelBoundNames: Set<string>): ts.CallExpression | undefined {
  for (const suppressorName of SUPPRESSOR_METHOD_NAMES) {
    if (!isPropertyCall(node, suppressorName)) continue;
    const receiver = (node.expression as ts.PropertyAccessExpression).expression;
    const directChain =
      ts.isCallExpression(receiver) &&
      ts.isPropertyAccessExpression(receiver.expression) &&
      SCOPED_METHOD_NAMES.has(receiver.expression.name.text);
    const viaBoundVariable = ts.isIdentifier(receiver) && roleOrLabelBoundNames.has(receiver.text);
    if (directChain || viaBoundVariable) return node;
  }
  return undefined;
}

function scanSourceFile(sourceFile: ts.SourceFile): Omit<LocatorScopingFinding, "file">[] {
  const findings: Omit<LocatorScopingFinding, "file">[] = [];
  const roleOrLabelBoundNames = collectRoleOrLabelBoundNames(sourceFile);

  function visit(node: ts.Node): void {
    if (isUnscopedPageLocator(node)) {
      const { line, column } = positionOf(sourceFile, node.getStart());
      findings.push({ line, column, kind: "unscoped-page-locator", snippet: snippetOf(node) });
    }

    const suppressed = suppressedRoleOrLabelCall(node, roleOrLabelBoundNames);
    if (suppressed !== undefined) {
      const { line, column } = positionOf(sourceFile, suppressed.getStart());
      findings.push({ line, column, kind: "suppressor-on-role-or-label-locator", snippet: snippetOf(suppressed) });
    }

    ts.forEachChild(node, visit);
  }

  visit(sourceFile);
  return findings;
}

/** Scans every `.ts`/`.tsx` file under `specsDir` for both locator-scoping hazards. */
export function findLocatorScopingIssues(specsDir: string): LocatorScopingFinding[] {
  const findings: LocatorScopingFinding[] = [];
  for (const file of listSpecFiles(specsDir)) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes only from our own glob walk under e2e/specs/, never external input
    const text = readFileSync(file, "utf8");
    const sourceFile = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    for (const finding of scanSourceFile(sourceFile)) {
      findings.push({ file, ...finding });
    }
  }
  return findings;
}

const KIND_LABEL: Record<LocatorScopingFinding["kind"], string> = {
  "unscoped-page-locator": "UNSCOPED (page.getByRole/getByLabel)",
  "suppressor-on-role-or-label-locator": "SUPPRESSOR (.first()/.last()/.nth() on getByRole/getByLabel)",
};

// Accepts an optional `<specsDir>` override (relative to webRoot), same
// pattern as check-no-dangerous-html.ts, so the test suite can point the
// real CLI at a fixture tree as a black box.
function main(): void {
  const [specsArg] = process.argv.slice(2);
  const specsDir = specsArg === undefined ? join(webRoot, "e2e", "specs") : resolve(webRoot, specsArg);
  const findings = findLocatorScopingIssues(specsDir);

  for (const finding of findings) {
    const rel = relative(webRoot, finding.file);
    console.error(
      `${rel}:${String(finding.line)}:${String(finding.column)} ${KIND_LABEL[finding.kind]} ${finding.snippet}`,
    );
  }

  if (findings.length > 0) {
    console.error(
      `\ncheck-e2e-locator-scoping found ${String(findings.length)} candidate(s). Each needs a legitimate-or-suspect` +
        " read (an ordered collection where position is under test, vs. a locator silencing a possible CSS-hidden" +
        " duplicate) — this script finds candidates, it does not clear or convict them. See docs/DECISIONS.md and" +
        " this mission's run-5 report for the read on every hit as of this run.",
    );
    // Informational by design: run 3's audit result ("no new defect")
    // was itself the miss, so this check's job is to make every hit
    // visible for a human read, not to fail CI on every `.first()` a
    // genuinely ordered collection needs (`cards.nth(i)` over job cards
    // is correct, not a violation). Flip to `process.exit(1)` only if
    // this mission ever wants to fail CI on an un-reviewed new hit.
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
