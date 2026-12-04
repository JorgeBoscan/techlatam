#!/usr/bin/env node
// Moves every executable inline <script> of a Next.js static export into a
// file, so the site's Content Security Policy can stay `script-src 'self'`
// (no hashes, no nonces, no 'unsafe-inline'). Run by `npm run build` and
// `npm run build:e2e` right after `next build`.
//
// Each inline script with no `type` (or a JavaScript `type`) is written to
// `_next/static/inline/<sha256 of its text>.js`, and the tag is rewritten in
// place as a blocking `<script src="/_next/static/inline/<hash>.js">` that
// keeps the original attributes (`id` and the rest). Same position, same
// order, never `async`/`defer`: the inline scripts are order-dependent (the
// Turbopack runtime and the flight payload queue), and a blocking external
// script runs at the same point an inline one did. Identical text hashes to
// the same file, so duplicates share one file.
//
// Only `application/ld+json` and `application/json` stay inline: they are
// data, never executed, so the policy does not govern them.
//
// Anything else that could run (async/defer on an inline script, module,
// importmap, speculationrules, an unknown type) fails the step, and so does
// an executable thing left after the move: an inline script, an `on*`
// attribute or a `javascript:` URL. Nothing is written when anything fails.
//
// No dependency, and no import of a sibling `.ts` file (tsc's "bundler"
// resolution rejects the explicit extension Node needs; see
// check-fixture-leakage.ts). `e2e/checks/scan-build-output.ts` carries a copy
// of the same HTML reading logic (the two cannot share a file), so it re-runs
// this step's check on the finished export but does not read the HTML any
// differently: a bug in the logic itself would be in both. Keep them in step.

import { createHash } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, relative } from "node:path";

/** Where moved scripts go, relative to the export root, and the URL they are served at. */
const INLINE_DIR = "_next/static/inline";

const DATA_TYPES = new Set(["application/ld+json", "application/json"]);
// The JavaScript MIME types of the HTML Standard ("JavaScript MIME type essence match"), minus `module`.
const JS_TYPES = new Set([
  "application/ecmascript",
  "application/javascript",
  "application/x-ecmascript",
  "application/x-javascript",
  "text/ecmascript",
  "text/javascript",
  "text/javascript1.0",
  "text/javascript1.1",
  "text/javascript1.2",
  "text/javascript1.3",
  "text/javascript1.4",
  "text/javascript1.5",
  "text/jscript",
  "text/livescript",
  "text/x-ecmascript",
  "text/x-javascript",
]);

export interface MoveResult {
  pages: number;
  /** Inline scripts rewritten to a file reference. */
  moved: number;
  /** Distinct files written, one per distinct script text. */
  files: number;
  /** Data scripts left inline: file (relative to the export) -> type -> count. */
  kept: Map<string, Map<string, number>>;
}

// A tiny HTML reader, by hand instead of one big regular expression: it must
// handle quotes that hold ">", comments, and script text that holds "<", and
// those regexes are slow in the worst case. e2e/checks/scan-build-output.ts
// has its own copy on purpose (see the header).
interface Tag {
  name: string;
  attributes: Map<string, string>;
  /** The text between the tag name and ">", kept as written. */
  attributeText: string;
  /** Index of "<". */
  from: number;
  /** Index after the tag, or after `</script>` for a script. */
  to: number;
  /** A script's text; "" for any other tag. */
  content: string;
}

const TAG_NAME = /[a-z][^\s/>]*/iy;

function skip(text: string, from: number, pattern: RegExp): number {
  let at = from;
  while (at < text.length && pattern.test(text.charAt(at))) at += 1;
  return at;
}

function readAttributeValue(text: string, from: number): { value: string; next: number } {
  const quote = text.charAt(from);
  if (quote === '"' || quote === "'") {
    const close = text.indexOf(quote, from + 1);
    const stop = close === -1 ? text.length : close;
    return { value: text.slice(from + 1, stop), next: stop + 1 };
  }
  const end = skip(text, from, /\S/);
  return { value: text.slice(from, end), next: end };
}

function parseAttributes(text: string): Map<string, string> {
  const attributes = new Map<string, string>();
  let at = 0;
  while (at < text.length) {
    const nameStart = skip(text, at, /[\s/]/);
    at = skip(text, nameStart, /[^\s/=]/);
    const name = text.slice(nameStart, at).toLowerCase();
    at = skip(text, at, /\s/);
    let value = "";
    if (text.charAt(at) === "=") {
      ({ value, next: at } = readAttributeValue(text, skip(text, at + 1, /\s/)));
    } else if (at === nameStart) {
      at += 1;
    }
    if (name !== "" && !attributes.has(name)) attributes.set(name, value);
  }
  return attributes;
}

/** Index of the ">" that ends a start tag, skipping quoted values; -1 if there is none. */
function findTagEnd(html: string, from: number): number {
  let quote = "";
  for (let at = from; at < html.length; at += 1) {
    const char = html.charAt(at);
    if (quote !== "") quote = char === quote ? "" : quote;
    else if (char === '"' || char === "'") quote = char;
    else if (char === ">") return at;
  }
  return -1;
}

function readTagAt(html: string, lower: string, from: number): Tag | null {
  TAG_NAME.lastIndex = from + 1;
  const match = TAG_NAME.exec(html);
  if (match === null) return null;
  const close = findTagEnd(html, from + 1 + match[0].length);
  if (close === -1) return null;
  const attributeText = html.slice(from + 1 + match[0].length, close);
  const tag: Tag = {
    name: match[0].toLowerCase(),
    attributes: parseAttributes(attributeText),
    attributeText,
    from,
    to: close + 1,
    content: "",
  };
  if (tag.name !== "script") return tag;
  const end = lower.indexOf("</script", close + 1);
  if (end === -1) throw new Error("a <script> is never closed");
  const endClose = html.indexOf(">", end);
  return { ...tag, to: endClose === -1 ? html.length : endClose + 1, content: html.slice(close + 1, end) };
}

/** Every start tag of a page, in order. Scripts carry their text; comments and script text are not read as tags. */
function readTags(html: string): Tag[] {
  const tags: Tag[] = [];
  const lower = html.toLowerCase();
  let at = html.indexOf("<");
  while (at !== -1) {
    let next = at + 1;
    if (html.startsWith("<!--", at)) {
      const close = html.indexOf("-->", at + 4);
      next = close === -1 ? html.length : close + 3;
    } else {
      const tag = readTagAt(html, lower, at);
      if (tag !== null) {
        tags.push(tag);
        next = tag.to;
      }
    }
    at = html.indexOf("<", next);
  }
  return tags;
}

function scriptType(tag: Tag): string {
  return (tag.attributes.get("type") ?? "").trim().toLowerCase();
}

type Decision = "move" | "keep";

/** Decides what to do with one inline script; throws on anything that must not ship. */
function decide(tag: Tag): Decision {
  for (const name of ["async", "defer"]) {
    if (tag.attributes.has(name)) throw new Error(`an inline script has "${name}", which would change when it runs`);
  }
  const type = scriptType(tag);
  if (type === "" || JS_TYPES.has(type)) return "move";
  if (DATA_TYPES.has(type)) return "keep";
  throw new Error(`an inline script has type "${type}", which this step does not move`);
}

/** Browsers drop tabs and newlines inside a URL and skip leading control characters and spaces. */
function isJavascriptUrl(value: string): boolean {
  // eslint-disable-next-line no-control-regex -- the control characters are the point: the URL parser skips them.
  const url = value.replace(/[\t\n\r]/g, "").replace(/^[\u0000-\u0020]+/, "");
  return url.toLowerCase().startsWith("javascript:");
}

function leftoversOf(tag: Tag): string[] {
  const found: string[] = [];
  const type = scriptType(tag);
  if (tag.name === "script" && !tag.attributes.has("src") && !DATA_TYPES.has(type)) {
    found.push(type === "" ? "inline script" : `inline script of type "${type}"`);
  }
  for (const [name, value] of tag.attributes) {
    if (/^on[a-z]/.test(name)) found.push(`inline event handler "${name}"`);
    // eslint-disable-next-line sonarjs/code-eval -- this reports a javascript: URL, it is not one.
    if (isJavascriptUrl(value)) found.push(`javascript: URL in "${name}"`);
  }
  return found;
}

/** Every executable thing left in a page: inline scripts, `on*` attributes and `javascript:` URLs. */
function findLeftovers(html: string): string[] {
  return readTags(html).flatMap(leftoversOf);
}

function sha256(text: string): string {
  return createHash("sha256").update(text, "utf8").digest("hex");
}

function htmlFiles(dir: string): string[] {
  const found: string[] = [];
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is the export root given on the command line, or a folder found under it.
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) found.push(...htmlFiles(full));
    else if (entry.name.endsWith(".html")) found.push(full);
  }
  return found.sort((a, b) => a.localeCompare(b));
}

interface PagePlan {
  file: string;
  html: string;
  /** hash -> script text, for the scripts this page moves. */
  scripts: Map<string, string>;
  moved: number;
  kept: Map<string, number>;
}

function planPage(file: string, source: string): PagePlan {
  const plan: PagePlan = { file, html: "", scripts: new Map(), moved: 0, kept: new Map() };
  let copied = 0;
  for (const tag of readTags(source)) {
    if (tag.name !== "script" || tag.attributes.has("src")) continue;
    if (decide(tag) === "keep") {
      plan.kept.set(scriptType(tag), (plan.kept.get(scriptType(tag)) ?? 0) + 1);
      continue;
    }
    const hash = sha256(tag.content);
    plan.scripts.set(hash, tag.content);
    plan.moved += 1;
    plan.html += `${source.slice(copied, tag.from)}<script${tag.attributeText} src="/${INLINE_DIR}/${hash}.js"></script>`;
    copied = tag.to;
  }
  plan.html += source.slice(copied);
  return plan;
}

/** Plans every page; throws, having written nothing, if any page cannot be moved cleanly. */
function planAll(outDir: string): PagePlan[] {
  const plans: PagePlan[] = [];
  const problems: string[] = [];
  for (const file of htmlFiles(outDir)) {
    try {
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes from htmlFiles(), under outDir.
      const plan = planPage(file, readFileSync(file, "utf8"));
      problems.push(
        ...findLeftovers(plan.html).map((leftover) => `${relative(outDir, file)}: ${leftover} is still there`),
      );
      plans.push(plan);
    } catch (error) {
      problems.push(`${relative(outDir, file)}: ${error instanceof Error ? error.message : String(error)}`);
    }
  }
  if (problems.length > 0) throw new Error(`${String(problems.length)} problem(s):\n  ${problems.join("\n  ")}`);
  return plans;
}

/** Rewrites every page under `outDir`. Throws, having written nothing, if any page cannot be moved cleanly. */
export function moveInlineScripts(outDir: string): MoveResult {
  const plans = planAll(outDir);
  const target = join(outDir, INLINE_DIR);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- the export folder given on the command line.
  mkdirSync(target, { recursive: true });
  const written = new Set<string>();
  const result: MoveResult = { pages: plans.length, moved: 0, files: 0, kept: new Map() };
  for (const plan of plans) {
    for (const [hash, content] of plan.scripts) {
      if (written.has(hash)) continue;
      written.add(hash);
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- the name is a sha256 hex digest inside target.
      writeFileSync(join(target, `${hash}.js`), content, "utf8");
    }
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- plan.file came from htmlFiles(), under outDir.
    writeFileSync(plan.file, plan.html, "utf8");
    result.moved += plan.moved;
    if (plan.kept.size > 0) result.kept.set(relative(outDir, plan.file), plan.kept);
  }
  result.files = written.size;
  return result;
}

function report(result: MoveResult): void {
  console.warn(
    `move-inline-scripts: ${String(result.pages)} page(s); moved ${String(result.moved)} inline script(s) into ` +
      `${String(result.files)} file(s) under ${INLINE_DIR}/`,
  );
  console.warn("left inline (data, never executed):");
  for (const [file, types] of result.kept) {
    const counts = [...types].map(([type, count]) => `${type} x${String(count)}`);
    console.warn(`  ${file}: ${counts.join(", ")}`);
  }
}

function main(): void {
  const outDir = process.argv[2];
  if (!outDir) {
    console.error("usage: node move-inline-scripts.ts <export-dir>");
    process.exitCode = 1;
    return;
  }
  try {
    report(moveInlineScripts(outDir));
  } catch (error) {
    console.error(`move-inline-scripts: FAIL, ${error instanceof Error ? error.message : String(error)}`);
    process.exitCode = 1;
  }
}

if (process.argv[1]?.endsWith("move-inline-scripts.ts") === true) {
  main();
}
