// v1-67, FR-010: the countries index and the landing page draw live numbers in the browser, so what they hand to the
// browser at build time must be view props only (names, counts, links). No company name of the countries file may
// appear in their built HTML or in their page payloads (`.txt`, the RSC data the client reads). The every-chunk scan
// of country-live-numbers.spec.ts covers the code bundles; this covers the pages. Coverage is not scanned: it shows
// its own company names (the coverage file's), by design.
//
// Falsifier (run by hand, v1-67): passing the whole countries file to `LiveCountriesIndex` as a prop writes every
// company name into countries.html and countries.txt, and the first test then fails.
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

import { expect, test } from "@playwright/test";

const OUT = new URL("../../out/", import.meta.url).pathname;
const LOCALES = ["en", "es", "pt"];

/** Every company name in the countries fixture, for a country and for each of its job types. */
function fixtureCompanyNames(): string[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- a fixed path inside this repo
  const file = JSON.parse(readFileSync(new URL("../../fixtures/countries.json", import.meta.url), "utf8")) as {
    countries: { top_companies: { name: string }[]; roles: Record<string, { top_companies: { name: string }[] }> }[];
  };
  const names = file.countries.flatMap((c) => [
    ...c.top_companies,
    ...Object.values(c.roles).flatMap((r) => r.top_companies),
  ]);
  return [...new Set(names.map((n) => n.name))];
}

/** The files of the countries index and of the landing page, per language (html, page payload `.txt`, route data). */
function pageFiles(root: string, locale: string): string[] {
  const files = [`${locale}.html`, `${locale}.txt`, `${locale}/countries.html`, `${locale}/countries.txt`];
  const own = (dir: string): string[] =>
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- the export folder of this build
    readdirSync(join(root, dir), { withFileTypes: true })
      .filter((e) => e.isFile())
      .map((e) => join(dir, e.name));
  return [...files, ...own(locale).filter((f) => f.includes("__next")), ...own(`${locale}/countries`)];
}

/** `file: name` for every company name found in the files. */
function leaks(root: string, names: readonly string[]): string[] {
  return LOCALES.flatMap((locale) =>
    pageFiles(root, locale).flatMap((file) => {
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- same
      const text = readFileSync(join(root, file), "utf8");
      return names.filter((n) => text.includes(n)).map((n) => `${file}: ${n}`);
    }),
  );
}

test("no company name is in the countries index or landing page HTML or payload files", () => {
  const names = fixtureCompanyNames();
  expect(names.length).toBeGreaterThan(5);
  expect(leaks(OUT, names)).toEqual([]);
});

/** Writes `text` to `file` under `root`, making its folder. */
function plant(root: string, file: string, text: string): void {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- a temporary folder made by this test
  mkdirSync(dirname(join(root, file)), { recursive: true });
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- same
  writeFileSync(join(root, file), text);
}

test("the scan does find a name planted in any of those files", () => {
  const root = mkdtempSync(join(tmpdir(), "leaks-"));
  try {
    for (const locale of LOCALES) {
      for (const file of [`${locale}.html`, `${locale}.txt`, `${locale}/countries.html`, `${locale}/countries.txt`]) {
        plant(root, file, "clean");
      }
      plant(root, `${locale}/__next.landing.txt`, "clean");
      plant(root, `${locale}/countries/__next.countries.txt`, "clean");
    }
    plant(root, "es/countries/__next.countries.txt", "x Northwind Labs y");
    plant(root, "pt/__next.landing.txt", "x Northwind Labs y");
    expect(leaks(root, ["Northwind Labs"])).toEqual([
      "es/countries/__next.countries.txt: Northwind Labs",
      "pt/__next.landing.txt: Northwind Labs",
    ]);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
