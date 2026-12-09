#!/usr/bin/env node
// Enforces, against the real `next build` export (never source): NFR-005
// ("the built site loads zero third-party script, font, style or image
// origins... a build check fails on any other origin") and the NFR-009
// half of the static-export guarantee (no server-runtime artifact in the
// exported output). Nothing else in the mission automates either check.
//
// One exemption, not an allowlist: the site's own configured origin.
// Google's "G" mark ships from our own origin
// (public/third-party/google/ -> out/third-party/google/), so every
// *relative* URL this scan finds is expected. But WP11's canonical and
// hreflang <link> tags (`lib/seo/site.ts`'s `siteOrigin()`/`absoluteUrl()`)
// are required by spec to be absolute, so the export legitimately
// contains the site's own origin written out in full (e.g.
// `https://techlatam.dev/en/countries`) hundreds of times. Flagging those
// is not catching a third party; it is catching ourselves (WP23 FIX 1).
//
// This CLI is run directly by `node` (next to check-locales.ts,
// check-fixture-leakage.ts, …), which rules out importing `site.ts`:
// tsc's "bundler" moduleResolution rejects an explicit `.ts` import
// specifier (TS5097) unless `allowImportingTsExtensions` is on, and that
// is a project-wide tsconfig change out of scope for a build-output
// scanner (check-fixture-leakage.ts's header documents this same
// constraint already). So the origin to exempt is never hardcoded and
// never imported — it is *derived from the export itself*: every page
// that has SEO metadata carries a `<link rel="canonical" href="…">`
// whose origin is, by definition, the site's own configured origin
// (`NEXT_PUBLIC_SITE_URL`, defaulted in `site.ts`). Reading it back out
// of the build means this scan can never drift from whatever origin the
// build actually used, including the day the domain changes — nothing
// here needs to change with it. If the export carries zero or more than
// one distinct canonical origin, nothing is exempted and the scan stays
// as strict as it was before this fix (fail closed).
//
// Anchors are out of scope: NFR-005 is about what the built site *loads*
// (scripts, fonts, styles, images). The `href` of an <a> or <area> is a
// link a person chooses to follow, not a load, so it is skipped; every
// other form still counts: <link href> of any rel, src, srcset, CSS
// url()/@import and JS imports. No host is named here: this is not an
// allowlist (v0-28, approved 2026-12-09, for the Sources page's followed
// links back to the job boards).
//
// If a real need for a genuine *third-party* origin ever appears, that is
// a finding to report, not a list to extend here (T104).

import { readdirSync, readFileSync } from "node:fs";
import { basename, extname, join, relative } from "node:path";

export interface Violation {
  file: string;
  detail: string;
}

// Deliberately excludes `.txt` (Next's RSC flight payloads, e.g.
// `out/index.txt`) and `.json` manifests. Checked against this build: a
// flight payload holds URLs as bare quoted JSON strings
// (`"/_next/static/chunks/…js"`), not `src="…"`/`href="…"` attributes or
// `url(...)`/`@import` forms, so none of the regexes below would match
// anything there anyway without a new "bare quoted path" pattern — and
// that pattern would false-positive on every other quoted string in the
// payload. Record this in review if a server component or a route with
// external data ever ships (review-cycle-1, non-blocking item 10).
const SCANNED_EXTENSIONS = new Set([".html", ".css", ".js", ".mjs"]);

// Next.js (output: "export", checked against the 16.4.6 build this scan
// was written for) never writes these into `out/`; they live only in
// `.next/server`, the build cache that is never shipped. Their presence in
// the export itself would mean a server component, API route or
// middleware crept into a static-export build (NFR-009). Re-check this
// list whenever Next's build output changes shape.
const SERVER_RUNTIME_ARTIFACTS = new Set([
  "server-reference-manifest.js",
  "server-reference-manifest.json",
  "middleware-manifest.json",
  "required-server-files.json",
  "next-server.js.nft.json",
]);

const ATTR_URL = /\b(?:src|href)\s*=\s*["']([^"']+)["']/gi;
const SRCSET_URL = /\bsrcset\s*=\s*["']([^"']+)["']/gi;
// Three separate, non-overlapping patterns (single-quoted, double-quoted,
// bare) instead of one pattern with a backreference or nested alternation
// quantifiers — sonarjs/super-linear-regex flags both of those shapes for
// their worst-case backtracking, even though this input is always a short,
// already-generated build artifact.
const CSS_URL_SINGLE = /url\(\s*'([^']*)'\s*\)/gi;
const CSS_URL_DOUBLE = /url\(\s*"([^"]*)"\s*\)/gi;
const CSS_URL_BARE = /url\(\s*([^'")\s]+)\s*\)/gi;
// `@import "…"` / `@import '…'` without `url(...)` is valid CSS and the
// most common way a third-party font arrives (T104 edge case names it by
// hand). The `url(...)` form of `@import` is already covered by the three
// patterns above, so this only needs the bare-string form.
const CSS_IMPORT_STRING = /@import\s+["']([^"']+)["']/gi;
// `new Worker("…")` loads a script from a URL exactly like `fetch`/`import`
// do, so it names an origin the same way.
const JS_IMPORT_URL = /\b(?:fetch|import|Worker)\(\s*["']([^"']+)["']/gi;

// Matches a whole `<link ...>` tag so `rel` and `href` can be read back
// out regardless of attribute order (Next.js emits `rel` before `href`,
// but nothing requires that).
const LINK_TAG = /<link\b[^>]*>/gi;

/** Reads one `attr="value"` pair out of an already-matched tag string. */
function readTagAttr(tag: string, attr: string): string | undefined {
  // eslint-disable-next-line security/detect-non-literal-regexp -- attr is always one of this file's own literals ("rel"/"href"), never external input.
  return new RegExp(`\\b${attr}\\s*=\\s*["']([^"']*)["']`, "i").exec(tag)?.[1];
}

/**
 * The origin every `<link rel="canonical">` in `content` points at (T104/WP23
 * FIX 1 — see the file header). Usually zero or one per file; a page with
 * no SEO metadata (the app shell, 404) legitimately has none.
 */
function findCanonicalOrigins(content: string): string[] {
  const origins: string[] = [];
  for (const tagMatch of content.matchAll(LINK_TAG)) {
    const tag = tagMatch[0];
    if (readTagAttr(tag, "rel") !== "canonical") continue;
    const href = readTagAttr(tag, "href");
    if (href === undefined || href === "") continue;
    try {
      origins.push(new URL(href).origin);
    } catch {
      // Not an absolute URL; a canonical link is always supposed to be
      // one (NFR-005), but a malformed one is the external-origin scan's
      // problem to catch, not this detector's to swallow or crash on.
    }
  }
  return origins;
}

/**
 * The site's own origin, derived from its own canonical links rather than
 * hardcoded or imported (file header). `undefined` when the export has
 * zero or more than one distinct canonical origin — fails closed, exempting
 * nothing, which is the scan's original (and still correct) behaviour.
 */
function detectSiteOrigin(exportDir: string): string | undefined {
  const origins = new Set<string>();
  walk(exportDir, (filePath) => {
    if (extname(filePath) !== ".html") return;
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- filePath is produced by walk() above, which only ever descends from exportDir.
    const content = readFileSync(filePath, "utf8");
    for (const origin of findCanonicalOrigins(content)) origins.add(origin);
  });
  return origins.size === 1 ? [...origins][0] : undefined;
}

/** data: and blob: URLs name no host, so they are not a third-party origin (T104 edge case). */
function isExternalOrigin(url: string, ownOrigin: string | undefined): boolean {
  const trimmed = url.trim();
  if (trimmed === "" || trimmed.startsWith("#") || trimmed.startsWith("data:") || trimmed.startsWith("blob:")) {
    return false;
  }
  if (trimmed.startsWith("//")) return true; // protocol-relative still names a host.
  if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(trimmed)) return false;
  if (ownOrigin !== undefined && (trimmed === ownOrigin || trimmed.startsWith(`${ownOrigin}/`))) return false;
  return true;
}

// An <a> or <area> tag: its href is navigation a person chooses to follow, never a load (see the header).
const ANCHOR_TAG = /<(?:a|area)\b[^>]*>/gi;
const HREF_ATTR = /\bhref\s*=\s*["'][^"']*["']/gi;

function extractAttrUrls(content: string): string[] {
  const loads = content.replace(ANCHOR_TAG, (tag) => tag.replace(HREF_ATTR, ""));
  return [...loads.matchAll(ATTR_URL)].map((match) => match[1] ?? "");
}

function extractSrcsetUrls(content: string): string[] {
  const urls: string[] = [];
  for (const match of content.matchAll(SRCSET_URL)) {
    for (const entry of (match[1] ?? "").split(",")) {
      const url = entry.trim().split(/\s+/)[0];
      if (url) urls.push(url);
    }
  }
  return urls;
}

function extractCssUrls(content: string): string[] {
  return [
    ...[...content.matchAll(CSS_URL_SINGLE)].map((match) => match[1] ?? ""),
    ...[...content.matchAll(CSS_URL_DOUBLE)].map((match) => match[1] ?? ""),
    ...[...content.matchAll(CSS_URL_BARE)].map((match) => match[1] ?? ""),
    ...[...content.matchAll(CSS_IMPORT_STRING)].map((match) => match[1] ?? ""),
  ];
}

function extractJsUrls(content: string): string[] {
  return [...content.matchAll(JS_IMPORT_URL)].map((match) => match[1] ?? "");
}

function extractUrls(content: string, ext: string): string[] {
  const urls = [...extractAttrUrls(content), ...extractSrcsetUrls(content)];
  if (ext === ".html" || ext === ".css") urls.push(...extractCssUrls(content));
  if (ext === ".html" || ext === ".js" || ext === ".mjs") urls.push(...extractJsUrls(content));
  return urls;
}

/** Recursively visits every file under dir. dir is always a path this CLI resolves itself, never external input. */
function walk(dir: string, visit: (filePath: string) => void): void {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see the function comment above.
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      walk(full, visit);
    } else {
      visit(full);
    }
  }
}

export function scanExternalOrigins(exportDir: string): Violation[] {
  const ownOrigin = detectSiteOrigin(exportDir);
  const violations: Violation[] = [];
  walk(exportDir, (filePath) => {
    const ext = extname(filePath);
    if (!SCANNED_EXTENSIONS.has(ext)) return;
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- filePath is produced by walk() above, which only ever descends from exportDir.
    const content = readFileSync(filePath, "utf8");
    for (const url of extractUrls(content, ext)) {
      if (isExternalOrigin(url, ownOrigin)) {
        violations.push({ file: relative(exportDir, filePath), detail: `external origin "${url}"` });
      }
    }
  });
  return violations;
}

export function scanServerRuntimeArtifacts(exportDir: string): Violation[] {
  const violations: Violation[] = [];
  walk(exportDir, (filePath) => {
    const name = basename(filePath);
    if (SERVER_RUNTIME_ARTIFACTS.has(name)) {
      violations.push({
        file: relative(exportDir, filePath),
        detail: `server-runtime artifact "${name}" must not appear in a static export (NFR-009)`,
      });
    }
  });
  return violations;
}

// T017: nothing executable may stay inline, because the site's policy is
// `script-src 'self'`. scripts/move-inline-scripts.ts moves them and checks
// its own work; this re-runs the check on the finished export, so it fails if
// the step is skipped or broken. It uses the same HTML reading logic as that
// step, copied here because no script can import another (tsc rejects the
// ".ts" an import needs), so a bug in the logic itself would be in both: keep
// the two in step. Only the two JSON data types may
// stay inline.
const INLINE_DATA_TYPES = new Set(["application/ld+json", "application/json"]);

interface HtmlTag {
  name: string;
  attributes: Map<string, string>;
  /** Index after the tag, or after `</script>` for a script. */
  to: number;
}

const HTML_TAG_NAME = /[a-z][^\s/>]*/iy;

function skipWhile(text: string, from: number, pattern: RegExp): number {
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
  const end = skipWhile(text, from, /\S/);
  return { value: text.slice(from, end), next: end };
}

function readAttributes(text: string): Map<string, string> {
  const attributes = new Map<string, string>();
  let at = 0;
  while (at < text.length) {
    const nameStart = skipWhile(text, at, /[\s/]/);
    at = skipWhile(text, nameStart, /[^\s/=]/);
    const name = text.slice(nameStart, at).toLowerCase();
    at = skipWhile(text, at, /\s/);
    let value = "";
    if (text.charAt(at) === "=") {
      ({ value, next: at } = readAttributeValue(text, skipWhile(text, at + 1, /\s/)));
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

function readTagAt(html: string, lower: string, from: number): HtmlTag | null {
  HTML_TAG_NAME.lastIndex = from + 1;
  const match = HTML_TAG_NAME.exec(html);
  if (match === null) return null;
  const nameEnd = from + 1 + match[0].length;
  const close = findTagEnd(html, nameEnd);
  if (close === -1) return null;
  const name = match[0].toLowerCase();
  const attributes = readAttributes(html.slice(nameEnd, close));
  if (name !== "script") return { name, attributes, to: close + 1 };
  const end = lower.indexOf("</script", close + 1);
  const endClose = html.indexOf(">", end);
  return { name, attributes, to: end === -1 || endClose === -1 ? html.length : endClose + 1 };
}

/** Every start tag of a page, in order. Comments and script text are not read as tags. */
function readHtmlTags(html: string): HtmlTag[] {
  const tags: HtmlTag[] = [];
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

/** Browsers drop tabs and newlines inside a URL and skip leading control characters and spaces. */
function isJavascriptUrl(value: string): boolean {
  // eslint-disable-next-line no-control-regex -- the control characters are the point: the URL parser skips them.
  const url = value.replace(/[\t\n\r]/g, "").replace(/^[\u0000-\u0020]+/, "");
  return url.toLowerCase().startsWith("javascript:");
}

function inlineExecutablesOf(tag: HtmlTag): string[] {
  const found: string[] = [];
  const type = (tag.attributes.get("type") ?? "").trim().toLowerCase();
  if (tag.name === "script" && !tag.attributes.has("src") && !INLINE_DATA_TYPES.has(type)) {
    found.push(type === "" ? "executable inline script" : `executable inline script of type "${type}"`);
  }
  for (const [name, value] of tag.attributes) {
    if (/^on[a-z]/.test(name)) found.push(`inline event handler "${name}"`);
    // eslint-disable-next-line sonarjs/code-eval -- this reports a javascript: URL, it is not one.
    if (isJavascriptUrl(value)) found.push(`javascript: URL in "${name}"`);
  }
  return found;
}

function findInlineExecutables(html: string): string[] {
  return readHtmlTags(html).flatMap(inlineExecutablesOf);
}

export function scanInlineExecutables(exportDir: string): Violation[] {
  const violations: Violation[] = [];
  walk(exportDir, (filePath) => {
    if (extname(filePath) !== ".html") return;
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- filePath is produced by walk() above, which only ever descends from exportDir.
    for (const detail of findInlineExecutables(readFileSync(filePath, "utf8"))) {
      violations.push({ file: relative(exportDir, filePath), detail });
    }
  });
  return violations;
}

function main(): void {
  const exportDir = process.argv[2];
  if (!exportDir) {
    console.error("usage: node scan-build-output.ts <export-dir>");
    process.exitCode = 1;
    return;
  }
  const violations = [
    ...scanExternalOrigins(exportDir),
    ...scanServerRuntimeArtifacts(exportDir),
    ...scanInlineExecutables(exportDir),
  ];
  if (violations.length > 0) {
    console.error(`FAIL: ${String(violations.length)} build-output violation(s) in ${exportDir}:`);
    for (const violation of violations) console.error(`  ${violation.file}: ${violation.detail}`);
    process.exitCode = 1;
    return;
  }
  console.warn(
    `OK: ${exportDir} has zero external origins, no server-runtime artifacts and no executable inline scripts.`,
  );
}

if (process.argv[1]?.endsWith("scan-build-output.ts") === true) {
  main();
}
