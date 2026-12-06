#!/usr/bin/env node
// A deploy build must never publish the invented test data in web/fixtures/: the company names in
// coverage.json ("Alderwood Labs", …) and in countries.json's top companies ("Northwind Labs", …) exist only
// so local, test and e2e builds have something to show. In a deploy build (DEPLOY_BUILD=1) Coverage reads the
// real counts `stats coverage` wrote and the country pages have no numbers until `stats` writes countries;
// this check is the tripwire if a fixture ever reaches the export anyway, including a client JS bundle. Names
// are read from the fixtures at check time, so they cannot drift. Outside a deploy build it does nothing:
// those builds use the fixtures on purpose.
//
// Usage: node scripts/check-no-fixture-data.ts <export dir>
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const fixtures = resolve(dirname(fileURLToPath(import.meta.url)), "../fixtures");

interface Fixtures {
  coverage: { companies: { name: string }[] };
  countries: { countries: { top_companies: { name: string }[] }[] };
}

function readFixture<K extends keyof Fixtures>(name: K): Fixtures[K] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- one of two fixed file names under web/fixtures
  return JSON.parse(readFileSync(resolve(fixtures, `${name}.json`), "utf8")) as Fixtures[K];
}

function inventedNames(): string[] {
  const coverage = readFixture("coverage").companies.map((c) => c.name);
  const countries = readFixture("countries").countries.flatMap((c) => c.top_companies.map((t) => t.name));
  return [...new Set([...coverage, ...countries])];
}

function exportedFiles(dir: string): string[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- the export dir given on the command line
  return readdirSync(dir, { recursive: true, encoding: "utf8" })
    .filter((f) => [".html", ".txt", ".js"].some((ext) => f.endsWith(ext)))
    .map((f) => join(dir, f));
}

function main(): void {
  const dir = process.argv[2];
  if (!dir) {
    process.stderr.write("usage: check-no-fixture-data.ts <export dir>\n");
    process.exit(1);
  }
  if (process.env.DEPLOY_BUILD !== "1") {
    process.stdout.write("check-no-fixture-data: skipped (not a deploy build)\n");
    return;
  }
  const names = inventedNames();
  const hits: string[] = [];
  for (const file of exportedFiles(dir)) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- files under the export dir given on the command line
    const text = readFileSync(file, "utf8");
    for (const name of names.filter((n) => text.includes(n))) hits.push(`${relative(dir, file)}: "${name}"`);
  }
  if (hits.length > 0) {
    process.stderr.write(`check-no-fixture-data: invented fixture names in a deploy build:\n  ${hits.join("\n  ")}\n`);
    process.exit(1);
  }
  process.stdout.write(`check-no-fixture-data: ok (${String(names.length)} fixture names, none published)\n`);
}

main();
