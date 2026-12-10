#!/usr/bin/env node
// T055 + T057's mechanical proof, run against the real static export
// (`out/`), the same way `check-no-job-text.ts` and `check-fixture-
// leakage.ts` do. Two independent checks, one CLI (one pass over the
// build output is cheaper than two, and both read the same files):
//
//   1. Sitemap/robots consistency (T055's named main risk): every URL
//      `sitemap.xml` lists must not carry `noindex` on its own page,
//      and every page that *does* carry `noindex` must be absent from
//      the sitemap. Both directions, over the real built output — this
//      is what stops the sitemap's hand-written enumeration from
//      drifting out of sync with each page's own `robots` metadata.
//   2. Structured data (T057): zero `JobPosting` anywhere, paired with
//      the positive control FR-026 requires — `Organization`, `WebSite`
//      and `WebApplication` must all be found somewhere in the same
//      run, or the "found zero JobPosting" result could mean "the
//      parser read nothing" instead of "there is none". Also: every
//      `<script src=…>` in the output must be one of the two allowed,
//      same-origin scripts — a stray third-party script tag anywhere
//      is itself a violation (web/AGENTS.md: "no third-party scripts").
import { existsSync, globSync, readFileSync } from "node:fs";
import { basename, join, relative, resolve } from "node:path";

export interface Violation {
  readonly file: string;
  readonly reason: string;
}

const HTML_GLOBS = ["**/*.html"];
// Next's own export-wide 404/not-found pages carry no page-level route
// and are never a sitemap/robots concern (T055: "the 404 page" is
// handled by `sitemap.ts` never listing a path for it, not by this
// scan skipping it specially — these two file names are excluded here
// only so their own unrelated `noindex` status, if any, isn't double
// counted against a real route).
const IGNORED_FILES = new Set(["404.html", "_not-found.html"]);

function listHtmlFiles(outDir: string): string[] {
  return globSync(HTML_GLOBS, { cwd: outDir }).filter((f) => !IGNORED_FILES.has(basename(f)));
}

/** The static export's own file-naming rule (`trailingSlash: false`): "/" -> index.html, "/en" -> en.html, "/en/faq" -> en/faq.html. */
function urlPathToFile(pathname: string): string {
  const trimmed = pathname === "/" ? "index" : pathname.replace(/^\//, "");
  return `${trimmed}.html`;
}

/** The inverse of `urlPathToFile`, for turning a scanned file back into the pathname it serves. */
function fileToUrlPath(file: string): string {
  const withoutExt = file.replace(/\.html$/, "");
  return withoutExt === "index" ? "/" : `/${withoutExt}`;
}

/** The first capture group of a successful match: present by construction (the pattern has exactly one group and `exec`/`matchAll` only return a match when the whole pattern — group included — matched), never a forbidden `!` assertion. */
function group1(match: RegExpMatchArray): string {
  const value = match[1];
  if (value === undefined) {
    throw new Error("unreachable: a successful match of a one-group pattern always has a defined group 1");
  }
  return value;
}

export function parseSitemapPathnames(xml: string): string[] {
  return [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => new URL(group1(m)).pathname);
}

/** `undefined` means the page has no `<meta name="robots">` at all (defaults to indexable — Next only emits the tag when a page sets `robots` in its metadata). */
export function readRobotsMeta(html: string): { index: boolean; follow: boolean } | undefined {
  const match = /<meta name="robots" content="([^"]+)"/.exec(html);
  if (match === null) {
    return undefined;
  }
  const content = group1(match);
  return { index: !content.includes("noindex"), follow: !content.includes("nofollow") };
}

/** T055's two-directional consistency assertion, over the real built `sitemap.xml` and every page's own `robots` metadata. */
export function checkSitemapRobotsConsistency(outDir: string): Violation[] {
  const violations: Violation[] = [];
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- outDir is the CLI's own directory argument, the same trust boundary check-no-job-text.ts's scanDirectory already accepts.
  const sitemapXml = readFileSync(join(outDir, "sitemap.xml"), "utf8");
  const sitemapPathnames = new Set(parseSitemapPathnames(sitemapXml));

  // Direction 1: every sitemap URL's own page must not be noindex.
  for (const pathname of sitemapPathnames) {
    const file = join(outDir, urlPathToFile(pathname));
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file is built only from sitemap.xml's own <loc> entries (our own generated output), never external input.
    const html = readFileSync(file, "utf8");
    const robots = readRobotsMeta(html);
    if (robots?.index === false) {
      violations.push({ file, reason: `sitemap.xml lists "${pathname}", but its page is noindex` });
    }
  }

  // Direction 2: every noindex page must be absent from the sitemap.
  for (const file of listHtmlFiles(outDir)) {
    const fullPath = join(outDir, file);
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- fullPath comes only from globSync's own listing of outDir, never external input.
    const html = readFileSync(fullPath, "utf8");
    const robots = readRobotsMeta(html);
    const pathname = fileToUrlPath(file);
    if (robots?.index === false && sitemapPathnames.has(pathname)) {
      violations.push({ file: fullPath, reason: `page "${pathname}" is noindex but sitemap.xml still lists it` });
    }
  }
  return violations;
}

/** Recursively collects every string value assigned to an `"@type"` key, at any depth (an `offers.@type` nested under `WebApplication` is still worth finding, even though no check here needs it today). */
function collectTypes(value: unknown, found: Set<string>): void {
  if (Array.isArray(value)) {
    for (const item of value) {
      collectTypes(item, found);
    }
    return;
  }
  if (typeof value !== "object" || value === null) {
    return;
  }
  for (const [key, nested] of Object.entries(value)) {
    if (key === "@type" && typeof nested === "string") {
      found.add(nested);
    } else {
      collectTypes(nested, found);
    }
  }
}

function parseJsonLdBlocks(html: string): unknown[] {
  const blocks: unknown[] = [];
  for (const match of html.matchAll(/<script type="application\/ld\+json">(.*?)<\/script>/gs)) {
    blocks.push(JSON.parse(group1(match)));
  }
  return blocks;
}

const REQUIRED_TYPES = ["Organization", "WebSite", "WebApplication"];
const FORBIDDEN_TYPE = "JobPosting";
/** Same-origin only (web/AGENTS.md: "no third-party scripts"): Next's own chunks, plus `theme-init.js` ([locale]/layout.tsx's pre-paint theme script). */
const ALLOWED_SCRIPT_SRC = [/^\/_next\//, /^\/theme-init\.js$/];

interface FileStructuredDataScan {
  readonly types: ReadonlySet<string>;
  readonly badScriptSrcs: ReadonlyMap<string, string>;
}

/** One file's own JSON-LD types and any disallowed `<script src>` it contains — split out of `checkStructuredData` to keep both functions under the complexity budget. */
function scanFileForStructuredData(outDir: string, file: string): FileStructuredDataScan {
  const fullPath = join(outDir, file);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- fullPath comes only from globSync's own listing of outDir, never external input.
  const html = readFileSync(fullPath, "utf8");

  const types = new Set<string>();
  for (const block of parseJsonLdBlocks(html)) {
    collectTypes(block, types);
  }

  const badScriptSrcs = new Map<string, string>();
  for (const match of html.matchAll(/<script[^>]*\ssrc="([^"]+)"/g)) {
    const src = group1(match);
    if (!ALLOWED_SCRIPT_SRC.some((re) => re.test(src))) {
      badScriptSrcs.set(src, file);
    }
  }
  return { types, badScriptSrcs };
}

/** T057: the no-`JobPosting` control, paired with the positive control the same run must also pass — and the script-src allowlist (no third-party script anywhere). */
export function checkStructuredData(outDir: string): Violation[] {
  const violations: Violation[] = [];
  const foundTypes = new Set<string>();
  const jobPostingFiles: string[] = [];
  const badScriptSrcs = new Map<string, string>();

  for (const file of listHtmlFiles(outDir)) {
    const scan = scanFileForStructuredData(outDir, file);
    if (scan.types.has(FORBIDDEN_TYPE)) {
      jobPostingFiles.push(file);
    }
    for (const type of scan.types) {
      foundTypes.add(type);
    }
    for (const [src, srcFile] of scan.badScriptSrcs) {
      if (!badScriptSrcs.has(src)) {
        badScriptSrcs.set(src, srcFile);
      }
    }
  }

  for (const required of REQUIRED_TYPES) {
    if (!foundTypes.has(required)) {
      violations.push({
        file: outDir,
        reason: `positive control failed: no "${required}" found anywhere in the build output`,
      });
    }
  }
  for (const file of jobPostingFiles) {
    violations.push({
      file,
      reason: `forbidden "${FORBIDDEN_TYPE}" JSON-LD type found — the service has no public job pages`,
    });
  }
  for (const [src, file] of badScriptSrcs) {
    violations.push({ file, reason: `third-party or unrecognised <script src="${src}">` });
  }
  return violations;
}

/** A page's own `<link rel="canonical">` plus its `hrefLang` alternates, keyed by `hrefLang` (`x-default` excluded — it always duplicates the `en` entry, so it carries no reciprocity information of its own). `undefined` canonical/empty alternates both mean "this page opts out of the SEO surface" (every signed-in app shell page: no canonical, no hreflang at all) — those pages are deliberately skipped by both checks below, not flagged. */
interface PageSeoTags {
  readonly canonical: string | undefined;
  readonly alternates: ReadonlyMap<string, string>;
  readonly title: string | undefined;
  readonly description: string | undefined;
}

function readSeoTags(html: string): PageSeoTags {
  const canonicalMatch = /<link rel="canonical" href="([^"]+)"/.exec(html);
  const titleMatch = /<title>([^<]*)<\/title>/.exec(html);
  const descriptionMatch = /<meta name="description" content="([^"]*)"/.exec(html);
  const alternates = new Map<string, string>();
  for (const match of html.matchAll(/<link rel="alternate" hrefLang="([^"]+)" href="([^"]+)"/g)) {
    const [hreflang, href] = [match[1], match[2]];
    if (hreflang !== undefined && href !== undefined && hreflang !== "x-default") {
      alternates.set(hreflang, href);
    }
  }
  return {
    canonical: canonicalMatch === null ? undefined : group1(canonicalMatch),
    alternates,
    title: titleMatch === null ? undefined : group1(titleMatch),
    description: descriptionMatch === null ? undefined : group1(descriptionMatch),
  };
}

/** Every file in the export that carries a canonical tag, keyed the same way `listHtmlFiles` names them — this is the SEO surface T053/T054 are about (the sitemap/hreflang-bearing public pages), never the signed-in app shell pages that opt out by having no canonical at all. */
function readSeoSurface(outDir: string): Map<string, PageSeoTags> {
  const pages = new Map<string, PageSeoTags>();
  for (const file of listHtmlFiles(outDir)) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes only from globSync's own listing of outDir, never external input.
    const html = readFileSync(join(outDir, file), "utf8");
    const tags = readSeoTags(html);
    if (tags.canonical !== undefined) {
      pages.set(file, tags);
    }
  }
  return pages;
}

/** T054's mechanical reciprocity + dangling-alternate proof, over the real built `hreflang` tags: every alternate a page lists must point at a page that exists and that, in turn, lists an identical alternate set back — "identical", not merely "lists this page", because a healthy locale group (T054's own invariant, confirmed by hand against the real export) shares one set of alternates verbatim, differing only in which entry is each page's own canonical. */
export function checkHreflangReciprocity(outDir: string): Violation[] {
  const violations: Violation[] = [];
  const pages = readSeoSurface(outDir);

  for (const [file, { alternates }] of pages) {
    for (const [hreflang, href] of alternates) {
      const targetFile = urlPathToFile(new URL(href).pathname);
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- targetFile is derived from our own build's hrefLang tags, never external input.
      if (!existsSync(join(outDir, targetFile))) {
        violations.push({
          file: join(outDir, file),
          reason: `dangling alternate: hrefLang="${hreflang}" points to "${href}", which is absent from the export`,
        });
        continue;
      }
      const target = pages.get(targetFile);
      const reciprocal =
        target?.alternates.size === alternates.size &&
        [...alternates].every(([h, hr]) => target.alternates.get(h) === hr);
      if (!reciprocal) {
        violations.push({
          file: join(outDir, file),
          reason: `hrefLang="${hreflang}" points to "${href}", which does not list this page back among an identical alternate set (reciprocity broken)`,
        });
      }
    }
  }
  return violations;
}

/** Records that `page` has `text`, once per page; nothing for an absent text. */
function addPage(byText: Map<string, string[]>, text: string | undefined, page: string): void {
  if (text !== undefined) byText.set(text, [...new Set([...(byText.get(text) ?? []), page])]);
}

/** T053's uniqueness proof: no two pages in the SEO surface share a `<title>` or a `<meta name="description">`, checked mechanically over the real built output rather than trusted per-page. */
export function checkTitleDescriptionUniqueness(outDir: string): Violation[] {
  const violations: Violation[] = [];
  const byTitle = new Map<string, string[]>();
  const byDescription = new Map<string, string[]>();
  for (const [file, { title, description }] of readSeoSurface(outDir)) {
    // `/` (index.html) is the language-neutral entry whose title, description and Open Graph tags are the en landing's
    // on purpose (v0-40): it counts as that page, so it may repeat them but nothing else may.
    const page = file === "index.html" ? "en.html" : file;
    addPage(byTitle, title, page);
    addPage(byDescription, description, page);
  }
  for (const [title, files] of byTitle) {
    if (files.length > 1) {
      violations.push({ file: files.join(", "), reason: `duplicate <title> "${title}" across: ${files.join(", ")}` });
    }
  }
  for (const [description, files] of byDescription) {
    if (files.length > 1) {
      violations.push({
        file: files.join(", "),
        reason: `duplicate description "${description}" across: ${files.join(", ")}`,
      });
    }
  }
  return violations;
}

function scanDirectory(outDir: string): { violations: Violation[]; filesScanned: number } {
  const files = listHtmlFiles(outDir);
  const violations = [
    ...checkSitemapRobotsConsistency(outDir),
    ...checkStructuredData(outDir),
    ...checkHreflangReciprocity(outDir),
    ...checkTitleDescriptionUniqueness(outDir),
  ];
  return { violations, filesScanned: files.length };
}

function main(): void {
  const dirArg = process.argv[2];
  if (dirArg === undefined) {
    console.error("usage: check-search-surface.ts <directory-of-build-output>");
    process.exit(1);
  }
  const outDir = resolve(dirArg);
  const { violations, filesScanned } = scanDirectory(outDir);
  if (filesScanned === 0) {
    console.error(
      `check-search-surface scanned 0 files under "${dirArg}" — nothing was checked, so this is a failure.`,
    );
    process.exit(1);
  }
  for (const v of violations) {
    console.error(`${relative(process.cwd(), v.file)}: ${v.reason}`);
  }
  if (violations.length > 0) {
    console.error(
      `\ncheck-search-surface scanned ${String(filesScanned)} file(s), found ${String(violations.length)} violation(s).`,
    );
    process.exit(1);
  }
  console.error(`check-search-surface scanned ${String(filesScanned)} file(s), found none.`);
}

if (process.argv[1] !== undefined && resolve(process.argv[1]).endsWith("check-search-surface.ts")) {
  main();
}
