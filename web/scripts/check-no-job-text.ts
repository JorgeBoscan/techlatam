#!/usr/bin/env node
// FR-020/C-004/SC-004 (T048) — LAYER 3 of the control, and the weakest
// one. Read this header before trusting this scan's exit code.
//
// The real control for C-004 is structural, not this file: every
// published page's data comes from `web/fixtures/countries.json`,
// validated against `web/schemas/countries.v1.json` (`validate.ts`),
// which has no job-title or job-description field anywhere and is
// `additionalProperties: false` at every level (see that schema's own
// top-level `description`). Job text cannot structurally travel that
// path — there is no field for it to occupy. That schema argument,
// pinned by `validate.schema-pin.test.ts`'s field-set comparison, is
// the primary control for generated data. `scripts/check-fixture-
// leakage.ts` is the mechanical control for the one surface the schema
// does not reach: `web/content/countries/**`'s hand-written intro
// prose, which a human writes and could paste real job text into — it
// checks that prose against the known company strings and source hosts
// in `/data-sample`, a closed set, so it cannot cry wolf on ordinary
// writing. See that file's header.
//
// This scan is neither of those. It is a TRIPWIRE: a shape-based
// heuristic over every published page, kept because it catches some
// real mistakes a producer could make in the one genuinely free-text
// field the schema allows (`top_companies[].name`) or in prose, that
// the fixture-substring check (which only knows about data-sample's
// specific strings) cannot. Review cycle 2 (reviewer-renata) planted 16
// violations by hand and this scan missed 15 of them, in four families
// that are this heuristic's own shape, not bugs to patch one at a time:
//
//   1. English-only. `ROLE_NOUN` is a fixed English lexicon. A
//      Portuguese ("Desenvolvedor", "Analista") or Spanish
//      ("Ingeniero") role title is invisible to it, on a site with two
//      other published locales.
//   2. The trailing-capital exclusion is a bypass, not just a
//      refinement. It exists so "Developer Tools Inc" / "Engineer
//      Holdings SA" don't false-positive, but it also means any real
//      title followed by a capitalized word is invisible —
//      "Senior Backend Engineer Wanted", "Tech Lead Pleno Remoto". A
//      leak is *more* likely to carry its employer or a call to action
//      than to appear bare, so this hole sits exactly where real job
//      text is strongest.
//   3. `ROLE_NOUN` is a finite guess at which nouns a future producer
//      might emit ("Head of Platform", "Product Owner", "SRE", "Growth
//      Hacker" are all real titles this list does not have). No fixed
//      list can be the closure of job titles.
//   4. `JOB_URL_PATTERN` only knew `/job/` and `/jobs/`; `/postings/`,
//      `/vacancy/`, `/careers/`, `/vagas/`, `/empleos/` and similar
//      shapes used to pass. Broadened below, but the set is still
//      enumerated, not exhaustive.
//
// Review cycle 2 also found two false positives on ordinary prose —
// "The Developer experience here is strong." and "Our Chief Executive
// Officer said so." — which matters because `web/content/countries/**`
// is hand-written prose (WP10's deliverable) that this scan also runs
// against. Both matched because the Title-Case run the regex captures
// can start with a capitalized determiner/pronoun ("The", "Our") that
// is never part of a real title; `LEADING_WORD_EXCLUDE` below drops
// any match whose first captured word is one of those, which clears
// both without narrowing the real detector (no caught plant in this
// file's tests starts with a determiner).
//
// Given all four blind spots, treat a clean exit from this script as
// "no tripwire tripped", never as "no job text present". The schema and
// the fixture-leakage check are what C-004 actually rests on.
//
// Kept from cycle 1: `PLANTED_JOB_TITLE_MARKER` and `JOB_CARD_MARKER`
// for the scanner-mechanics unit tests (offset/context reporting); see
// `scripts/e2e-violation-check.ts` (`npm run test:e2e-violation`) for
// the real end-to-end control: it builds `fixtures/countries.violation.json`
// through the actual `next build` and asserts the whole pipeline fails.

import { globSync, readFileSync, statSync } from "node:fs";
import { join, relative, resolve } from "node:path";

export const PLANTED_JOB_TITLE_MARKER = "Senior Widget Alignment Engineer";
export const JOB_CARD_MARKER = "data-tl-job-card";

// Scanned file types and why: HTML is the page itself; `.txt` is the
// static export's RSC payload (same rendered text, served to the
// client on navigation — review cycle 1 finding 5); `_next/static/**/*.js`
// is the client JS bundle, which can embed build-time data pulled into a
// "use client" module (review cycle 1, carried item 13: the whole
// countries fixture currently ships in one such chunk). Not scanned:
// images, fonts, source maps, CSS — none of these carry page prose, and
// a source map's embedded original source is addressed by finding 5's
// renderer-config fix, not a text scan.
export const SCAN_GLOBS = ["**/*.html", "**/*.txt", "_next/static/**/*.js"];

const ROLE_NOUN = [
  "Engineer",
  "Developer",
  "Manager",
  "Scientist",
  "Analyst",
  "Designer",
  "Architect",
  "Specialist",
  "Director",
  "Officer",
  "Lead",
  "Executive",
  "Consultant",
  "Administrator",
  "Coordinator",
  "Representative",
].join("|");
// eslint-disable-next-line security/detect-non-literal-regexp -- ROLE_NOUN is the fixed, module-level lexicon above, never external input.
const JOB_TITLE_SHAPE = new RegExp(`\\b((?:[A-Z][a-zA-Z]+\\s){1,3})(?:${ROLE_NOUN})\\b(?!\\s+[A-Z])`, "g");
// Review cycle 2, blind spot 4: widened past "/job/"/"/jobs/" to the
// other job-board-shaped path segments the reviewer planted
// ("/postings/", "/vacancy/", "/careers/") plus their Spanish/
// Portuguese equivalents, each singular or plural. Still an enumerated
// list, not a grammar — a future shape not on it is still a miss, which
// is exactly why this file is a tripwire and not the control.
// Flat alternation of literal segments (no nested groups, no "?"
// pluralization) rather than a more compact regex: fewer quantifiers
// and groups keeps this under the 20-point complexity budget
// (sonarjs/regex-complexity) that a `jobs?|postings?|vacanc(?:y|ies)…`
// form crosses.
const JOB_PATH_SEGMENT = [
  "job",
  "jobs",
  "posting",
  "postings",
  "vacancy",
  "vacancies",
  "career",
  "careers",
  "opening",
  "openings",
  "vaga",
  "vagas",
  "empleo",
  "empleos",
  "anuncio",
  "anuncios",
].join("|");
// eslint-disable-next-line security/detect-non-literal-regexp -- JOB_PATH_SEGMENT is the fixed, module-level lexicon above, never external input.
const JOB_URL_PATTERN = new RegExp(`\\/(?:${JOB_PATH_SEGMENT})\\/[^\\s"'<>)]+`, "gi");
// Review cycle 2's two false positives both matched because the
// leading Title-Case run started with a capitalized determiner or
// pronoun ("The Developer …", "Our … Officer …") — never part of a
// real job title. Dropping a match on this alone (not on word count or
// any other property of the real catches) clears both without
// narrowing coverage of an actual title.
const LEADING_WORD_EXCLUDE = new Set([
  "The",
  "A",
  "An",
  "Our",
  "Your",
  "My",
  "His",
  "Her",
  "Its",
  "Their",
  "This",
  "That",
  "These",
  "Those",
  "Some",
  "Many",
  "Any",
  "No",
  "Each",
  "Every",
]);

/**
 * Exemptions, by class. Three shapes in this site's own output trip the
 * tripwire above and are not job text; each is matched by the string or
 * pattern that makes it recognisable, never by file path. Pattern-scoped
 * on purpose: exempting a file would blind the scan to a real leak
 * landing in that same file later, which is the failure mode this whole
 * control exists for. An exemption only applies where its pattern
 * actually spans the flagged offset (see `isAllowlisted`), so a
 * genuine leak elsewhere in the same document still fails the build.
 *
 * Adding an entry is a scope decision, not a cleanup: state what the
 * thing is, and why C-004/F19 does not reach it.
 */
export interface JobTextAllowlistEntry {
  /** Global regex; must span the offset the scanner flagged. */
  readonly pattern: RegExp;
  /** What the matched text is, and why the rule does not reach it. */
  readonly reason: string;
}

export const JOB_TEXT_ALLOWLIST: readonly JobTextAllowlistEntry[] = [
  {
    // `src/app/[locale]/(app)/connect/docs-sections.tsx` (`SOURCE_EXAMPLE`)
    // and the Connect page prose it renders.
    pattern: /https:\/\/boards\.example\.com\/[a-z0-9-]+\/jobs\/\d+/g,
    reason:
      "The illustrative URL inside `SOURCE_EXAMPLE`, the sample `source` object the Connect page documents " +
      "(ARCHITECTURE §11). `boards.example.com` is an RFC 2606 reserved host, so it can never resolve to a " +
      "real job board and the path under it links to nothing. It is rendered only on the signed-in Connect " +
      "page, while F19 constrains what public pages may show — the rule does not reach it on either count. " +
      "Scoped to this host and shape rather than to `example.com` generally, so an invented posting URL on " +
      "the reserved domain is still caught.",
  },
  {
    // `src/types/api.d.ts` -> the generated API client, bundled into the
    // signed-in app's chunks.
    pattern: /"\/v1\/jobs\/\{id\}(?:\/status|\/apply-kit|\/reports)?"/g,
    reason:
      "An OpenAPI path template from `/api/openapi.yaml`, carried into the client bundle by the generated " +
      "typed request helper. `{id}` is a route parameter placeholder, so the string is the address of an " +
      "endpoint, not the text of a job. F19 constrains job titles, descriptions and job links on public " +
      "pages; a route template is none of those. The templates that exist are spelled out rather than " +
      "matched by a wildcard, so a new job endpoint is a deliberate re-read of this entry, not a silent pass. " +
      "`/apply-kit` and `/reports` are the F13 apply-kit and F14 job-report endpoints (v0-22): API route " +
      "templates in the generated client, not job links.",
  },
  {
    // `src/locales/{en,es,pt}/onboarding.json` -> `pastePlaceholder`.
    // The quotes may be backslash-escaped (at most three: JSON inside a JS string) when a locale file is bundled as a
    // `JSON.parse("…")` string; the bound keeps the pattern linear (sonarjs/super-linear-regex).
    pattern: /\\{0,3}"target_titles\\{0,3}": \[\\{0,3}"Backend Engineer\\{0,3}"\]/g,
    reason:
      "The `profile.v1` example payload in the onboarding paste field's placeholder, one per locale. " +
      "`target_titles` is what the user is asking us to look for, written by them — the inverse of job " +
      "text arriving from a source — and `Backend Engineer` here is UI copy teaching the payload's shape, " +
      "not a posting we hold. No public page renders it.",
  },
];

/** Whether an allowlist entry's match spans `offset`, and so exempts it. */
function isAllowlisted(text: string, offset: number): boolean {
  for (const { pattern } of JOB_TEXT_ALLOWLIST) {
    for (const match of text.matchAll(pattern)) {
      if (match.index <= offset && offset < match.index + match[0].length) {
        return true;
      }
    }
  }
  return false;
}

export interface JobTextViolation {
  readonly file: string;
  readonly offset: number;
  readonly reason: string;
  readonly context: string;
}

function contextAround(html: string, offset: number, length: number): string {
  const start = Math.max(0, offset - 40);
  const end = Math.min(html.length, offset + length + 40);
  return html.slice(start, end).replace(/\s+/g, " ").trim();
}

function findLiteral(html: string, needle: string, reason: string): JobTextViolation[] {
  const violations: JobTextViolation[] = [];
  let offset = html.indexOf(needle);
  while (offset !== -1) {
    violations.push({ file: "", offset, reason, context: contextAround(html, offset, needle.length) });
    offset = html.indexOf(needle, offset + needle.length);
  }
  return violations;
}

function findPattern(html: string, pattern: RegExp, reason: string): JobTextViolation[] {
  const violations: JobTextViolation[] = [];
  for (const match of html.matchAll(pattern)) {
    const offset = match.index;
    violations.push({ file: "", offset, reason, context: contextAround(html, offset, match[0].length) });
  }
  return violations;
}

function findJobTitleShape(html: string): JobTextViolation[] {
  const violations: JobTextViolation[] = [];
  for (const match of html.matchAll(JOB_TITLE_SHAPE)) {
    const offset = match.index;
    const leadingWords = match[1] ?? "";
    const firstWord = leadingWords.trim().split(/\s+/)[0] ?? "";
    if (LEADING_WORD_EXCLUDE.has(firstWord)) {
      continue;
    }
    violations.push({
      file: "",
      offset,
      reason: "job-title-shaped text found (role title, not a company name)",
      context: contextAround(html, offset, match[0].length),
    });
  }
  return violations;
}

/**
 * Scans one document's text. `file` is stamped onto every violation for
 * the caller's report. Matches that an entry in `JOB_TEXT_ALLOWLIST`
 * spans are dropped — see that table for each exemption's reason.
 */
export function scanTextForJobContent(text: string, file: string): JobTextViolation[] {
  const found = [
    ...findLiteral(text, PLANTED_JOB_TITLE_MARKER, "planted job-title marker found"),
    ...findLiteral(text, JOB_CARD_MARKER, "job-card structural marker found"),
    ...findJobTitleShape(text),
    ...findPattern(text, JOB_URL_PATTERN, "link to a job-detail-shaped path found"),
  ];
  return found.filter((v) => !isAllowlisted(text, v.offset)).map((v) => ({ ...v, file }));
}

function scanDirectory(dir: string): { violations: JobTextViolation[]; filesScanned: number } {
  // statSync().isFile(): a directory whose NAME matches a scan glob (the
  // webpack export emits some, Turbopack does not) would otherwise be handed
  // to readFileSync and throw EISDIR, killing the scan mid-run. That turned
  // this control into a crash rather than a verdict - it reported no
  // violations because it never finished, which is the worst failure mode a
  // guardrail has. glob v14 dropped `nodir`, and its withFileTypes Dirents
  // are node:fs Dirents without a relative() helper, so an explicit stat is
  // the clearest supported filter.
  const files = globSync(SCAN_GLOBS, { cwd: dir }).filter((file) =>
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- same provenance as the read below: globSync's own listing of dir.
    statSync(join(dir, file)).isFile(),
  );
  const violations: JobTextViolation[] = [];
  for (const file of files) {
    const fullPath = join(dir, file);
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- fullPath comes only from globSync's own listing of dir, never external input.
    const text = readFileSync(fullPath, "utf8");
    violations.push(...scanTextForJobContent(text, fullPath));
  }
  return { violations, filesScanned: files.length };
}

function main(): void {
  const dirArg = process.argv[2];
  if (dirArg === undefined) {
    console.error("usage: check-no-job-text.ts <directory-of-build-output>");
    process.exit(1);
  }
  const { violations, filesScanned } = scanDirectory(resolve(dirArg));
  // Review cycle 1, finding 4: a scan that read nothing used to exit 0,
  // indistinguishable from "scanned everything and found no job text" —
  // a renamed distDir, a reordered build, or a typo in the path all
  // silently turned this gate green.
  if (filesScanned === 0) {
    console.error(`check-no-job-text scanned 0 files under "${dirArg}" — nothing was checked, so this is a failure.`);
    process.exit(1);
  }
  for (const v of violations) {
    console.error(`${relative(process.cwd(), v.file)} @${String(v.offset)}: ${v.reason} — "…${v.context}…"`);
  }
  if (violations.length > 0) {
    console.error(
      `\ncheck-no-job-text scanned ${String(filesScanned)} file(s), found ${String(violations.length)} violation(s).`,
    );
    process.exit(1);
  }
  console.error(`check-no-job-text scanned ${String(filesScanned)} file(s), found none.`);
}

if (process.argv[1] !== undefined && resolve(process.argv[1]).endsWith("check-no-job-text.ts")) {
  main();
}
