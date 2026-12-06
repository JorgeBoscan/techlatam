// Which countries file the country pages are built from. Build-time only (the pages are a static export), so
// this module may read the filesystem; keep it out of client components (they import `country-routes.ts`).
//
//   - COUNTRIES_STATS_FILE set: the file `cmd/stats countries -out` wrote for this environment. A deploy build
//     sets it (.github/workflows/deploy-*.yml), so the live site shows real numbers.
//   - DEPLOY_BUILD=1 without it: the build fails. A deploy never falls back to the invented fixture; with no
//     data in the database, cmd/stats writes a file whose countries have no numbers (or none at all).
//   - Neither: the committed fixture (local, test and e2e builds).
import { readFileSync } from "node:fs";

import countriesData from "../../../fixtures/countries.json";
import type { CountriesFile } from "./types";
import { formatViolations, validateConfig, validateCountriesFile } from "./validate";

export type ValidCountriesFile = CountriesFile & { readonly config: NonNullable<CountriesFile["config"]> };

const loaded = new Map<string, ValidCountriesFile>();

function validated(data: unknown, source: string): ValidCountriesFile {
  const shape = validateCountriesFile(data);
  // The config check reads `config`, so it runs only on a file whose shape passed.
  const violations = shape.length > 0 ? shape : validateConfig(data as CountriesFile);
  if (violations.length > 0) {
    throw new Error(`${source} is invalid:\n${formatViolations(violations)}`);
  }
  return data as ValidCountriesFile;
}

function read(statsFile: string | undefined): ValidCountriesFile {
  if (statsFile) {
    // A path from the build's own environment (the deploy workflow), never from a request.
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- build-time path set by the deploy workflow
    return validated(JSON.parse(readFileSync(statsFile, "utf8")), statsFile);
  }
  if (process.env.DEPLOY_BUILD === "1") {
    throw new Error(
      "DEPLOY_BUILD=1 needs COUNTRIES_STATS_FILE (the file `stats countries -out` wrote); a deploy never ships the fixture",
    );
  }
  return validated(countriesData, "web/fixtures/countries.json");
}

/** The countries file this build uses, read and validated once per source. */
export function countriesFile(): ValidCountriesFile {
  const statsFile = process.env["COUNTRIES_STATS_FILE"];
  const key = statsFile ?? `fixture:${process.env.DEPLOY_BUILD ?? ""}`;
  let file = loaded.get(key);
  if (file === undefined) {
    file = read(statsFile);
    loaded.set(key, file);
  }
  return file;
}
