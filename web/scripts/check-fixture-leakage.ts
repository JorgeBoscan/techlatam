#!/usr/bin/env node
// FR-020/C-004/SC-004 — LAYER 2 of the control (see check-no-job-text.ts's
// header for layers 1 and 3).
//
// Layer 1 (the schema, `validate.ts`) is the real control for every
// field `web/fixtures/countries.json` produces, because the schema has
// no job-title/description field for a mistake to occupy. The one
// surface that argument does not reach is `web/content/countries/**`:
// hand-written country-intro prose (WP10's deliverable), free text a
// human writes and could paste a real job posting into. A classifier
// for "is this prose job text" is not attempted here — review cycle 2
// showed a lexicon-based one is both too narrow (misses non-English
// titles, an open-ended noun list) and too broad (flags ordinary
// sentences like "The Developer experience here is strong."), which is
// why `check-no-job-text.ts` is demoted to a tripwire instead of being
// trusted as the control.
//
// This check is not a classifier. It is a closed-set membership test:
// does any published page contain a string that is independently known,
// from `/data-sample`, to name a real company or a real source board —
// the two things a copy-pasted job posting would carry with it. That
// has no grammar to get wrong and nothing in ordinary prose should ever
// match it, because `/data-sample`'s company names and source hosts
// have no reason to appear in a country introduction otherwise.
//
//   - Company strings: every `name:` in `data-sample/companies/seed.yaml`.
//     Read from the file at check time, not copied into this script, so
//     the two cannot drift (AGENTS.md: curated data lives in data files).
//   - Source hosts: derived from the `source:` values actually present
//     in that same seed file (never hardcoded as "whichever of PRD
//     §8.1's sources we guess are configured") via SOURCE_HOST below,
//     which mirrors `schemas/data/companies/seed.json`'s `source` enum
//     (the allowed-source list, PRD §8.1) mapped to each vendor's own
//     public ATS/board domain. Only sources data-sample actually
//     configures are checked; an unrecognised `source:` value fails
//     loudly (`assertSourcesMapped`) rather than silently checking
//     nothing for it. Only `greenhouse`'s host is confirmed against an
//     in-repo reference (`job-boards.greenhouse.io`, ARCHITECTURE.md
//     §11 / testdata/source/job-complete.json); the rest are each
//     vendor's well-known public domain, unverified against anything in
//     this repository — correct them here if a later WP learns the real
//     shape differs.
//
// Deliberate non-collision note (review cycle 2): `countries.json`'s own
// `top_companies[].name` values ("Northwind Labs", "Riverstone
// Software", …) are invented for that fixture and are not drawn from
// `data-sample` at all. If one of them ever collided with a
// `data-sample` company string, this script would — correctly — fail
// the build on it, exactly as it would for a real leak; there is no
// special-case exemption for the web fixture's own invented names.
// `country-stats/index.collision.test.ts` asserts there is currently no
// such collision.
//
// No multilingual or classification claim is made here, and none is
// needed: this check does not need to recognise "job text" as a
// concept, only whether one of a small number of already-known strings
// is present.

import { globSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(scriptDir, "../..");
const seedFile = resolve(repoRoot, "data-sample/companies/seed.yaml");

// Same scanned file types as check-no-job-text.ts, and the same
// violation shape — duplicated rather than imported: a relative `.ts`
// import between two directly `node`-executed scripts is exactly what
// check-no-job-text.test.ts's header documents as unworkable here
// (tsc's handling of explicit `.ts` import specifiers vs. Node's native
// TypeScript runner), so each scanner script stays self-contained
// instead of risking that seam.
const SCAN_GLOBS = ["**/*.html", "**/*.txt", "_next/static/**/*.js"];

interface JobTextViolation {
  readonly file: string;
  readonly offset: number;
  readonly reason: string;
  readonly context: string;
}

// The vendor's own public ATS/board domain for every source PRD §8.1
// allows (schemas/data/companies/seed.json's `source` enum, kept in
// sync with that list by `assertSourcesMapped`). Not every entry here
// is necessarily configured in data-sample right now — only the ones
// that are get checked for (see `deriveConfiguredHosts`).
const SOURCE_HOST: Readonly<Record<string, string>> = {
  greenhouse: "greenhouse.io",
  lever: "lever.co",
  ashby: "ashbyhq.com",
  recruitee: "recruitee.com",
  personio: "personio.de",
  workable: "workable.com",
  pinpoint: "pinpointhq.com",
  getonboard: "getonbrd.com",
  himalayas: "himalayas.app",
  remoteok: "remoteok.com",
  jobicy: "jobicy.com",
  arbeitnow: "arbeitnow.com",
};

interface SeedCompanies {
  readonly names: readonly string[];
  readonly sources: readonly string[];
}

/**
 * `data-sample/companies/seed.yaml` is a flat list of `- name: … \n
 * source: … \n board: …` entries (schemas/data/companies/seed.json).
 * Not a general YAML parser — this reads only the two scalar fields
 * this check needs, by line shape, and is deliberately not a dependency
 * (AGENTS.md: "add a dependency only when it's clearly needed") for a
 * file this simple. If the seed file ever needs nested structures this
 * line-shape reading cannot express, reach for a real YAML library then.
 */
/** Returns the trimmed text after `key` on this line, or undefined if the (trimmed) line doesn't start with `key`. */
function valueAfterKey(line: string, key: string): string | undefined {
  const trimmed = line.trim();
  return trimmed.startsWith(key) ? trimmed.slice(key.length).trim() : undefined;
}

function readSeedCompanies(path: string): SeedCompanies {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- path is this module's own fixed, repo-relative constant, never external input.
  const raw = readFileSync(path, "utf8");
  const names: string[] = [];
  const sources: string[] = [];
  for (const line of raw.split("\n")) {
    // No regex here on purpose: these two fields have a fixed literal
    // prefix ("- name:" / "source:"), so plain string matching reads
    // them without the backtracking risk a `\s*(.+)$` pattern invites
    // on untrusted-shaped input (sonarjs/super-linear-regex).
    const name = valueAfterKey(line, "- name:");
    if (name !== undefined) {
      names.push(name);
      continue;
    }
    const source = valueAfterKey(line, "source:");
    if (source !== undefined) {
      sources.push(source);
    }
  }
  if (names.length === 0 || names.length !== sources.length) {
    throw new Error(
      `check-fixture-leakage could not read "${path}" as expected: found ${String(names.length)} ` +
        `name(s) and ${String(sources.length)} source(s); this file's line-shape reader assumes one ` +
        `"source:" line per "- name:" entry (see readSeedCompanies's comment) and the shape has drifted.`,
    );
  }
  return { names, sources };
}

function assertSourcesMapped(sources: readonly string[]): void {
  const unmapped = sources.filter((s) => !(s in SOURCE_HOST));
  if (unmapped.length > 0) {
    throw new Error(
      `check-fixture-leakage: data-sample/companies/seed.yaml configures source(s) ${unmapped.join(", ")} ` +
        `that SOURCE_HOST does not know a host for. Add them rather than silently checking nothing.`,
    );
  }
}

function deriveConfiguredHosts(sources: readonly string[]): readonly string[] {
  assertSourcesMapped(sources);
  const hosts = sources
    // eslint-disable-next-line security/detect-object-injection -- `s` is one of `sources`, already checked by assertSourcesMapped above to be a key of the fixed SOURCE_HOST table, never external input.
    .map((s) => SOURCE_HOST[s])
    .filter((host): host is string => host !== undefined);
  return [...new Set(hosts)];
}

function contextAround(text: string, offset: number, length: number): string {
  const start = Math.max(0, offset - 40);
  const end = Math.min(text.length, offset + length + 40);
  return text.slice(start, end).replace(/\s+/g, " ").trim();
}

function findLiteralAll(text: string, needle: string, reason: string): JobTextViolation[] {
  const violations: JobTextViolation[] = [];
  let offset = text.indexOf(needle);
  while (offset !== -1) {
    violations.push({ file: "", offset, reason, context: contextAround(text, offset, needle.length) });
    offset = text.indexOf(needle, offset + needle.length);
  }
  return violations;
}

export function scanTextForFixtureLeakage(
  text: string,
  file: string,
  companyNames: readonly string[],
  sourceHosts: readonly string[],
): JobTextViolation[] {
  const found = [
    ...companyNames.flatMap((name) =>
      findLiteralAll(text, name, `data-sample company string "${name}" found on a public page`),
    ),
    ...sourceHosts.flatMap((host) => findLiteralAll(text, host, `link to a configured source host "${host}" found`)),
  ];
  return found.map((v) => ({ ...v, file }));
}

function scanDirectory(
  dir: string,
  companyNames: readonly string[],
  sourceHosts: readonly string[],
): { violations: JobTextViolation[]; filesScanned: number } {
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
    violations.push(...scanTextForFixtureLeakage(text, fullPath, companyNames, sourceHosts));
  }
  return { violations, filesScanned: files.length };
}

function main(): void {
  const dirArg = process.argv[2];
  if (dirArg === undefined) {
    console.error("usage: check-fixture-leakage.ts <directory-of-build-output>");
    process.exit(1);
  }
  const { names, sources } = readSeedCompanies(seedFile);
  const hosts = deriveConfiguredHosts(sources);
  const { violations, filesScanned } = scanDirectory(resolve(dirArg), names, hosts);
  if (filesScanned === 0) {
    console.error(
      `check-fixture-leakage scanned 0 files under "${dirArg}" — nothing was checked, so this is a failure.`,
    );
    process.exit(1);
  }
  for (const v of violations) {
    console.error(`${relative(process.cwd(), v.file)} @${String(v.offset)}: ${v.reason} — "…${v.context}…"`);
  }
  if (violations.length > 0) {
    console.error(
      `\ncheck-fixture-leakage scanned ${String(filesScanned)} file(s), found ${String(violations.length)} violation(s).`,
    );
    process.exit(1);
  }
  console.error(
    `check-fixture-leakage scanned ${String(filesScanned)} file(s) against ${String(names.length)} ` +
      `data-sample company string(s) and ${String(hosts.length)} source host(s), found none.`,
  );
}

if (process.argv[1] !== undefined && resolve(process.argv[1]).endsWith("check-fixture-leakage.ts")) {
  main();
}
