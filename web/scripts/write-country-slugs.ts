// Writes src/lib/country-stats/country-slugs.json, the client-side slug table the locale menu maps country
// routes with (country-routes.ts), from the countries file this build uses: COUNTRIES_STATS_FILE when set (a
// deploy build, the file `stats countries` wrote), the fixture otherwise. Only iso2 and slugs, so no number or
// company name reaches a client bundle. The table is generated and git-ignored, so a deploy build leaves the
// checkout clean: `npm run build`, `build:e2e`, `build:e2e-real`, `dev`, `lint` and `test` write it first. It is
// rewritten only when it changes, so a running dev server is not reloaded for nothing.
//
// Usage: node scripts/write-country-slugs.ts
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

interface Country {
  iso2: string;
  slugs: { en: string; es: string; pt: string };
}

const web = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const statsFile = process.env["COUNTRIES_STATS_FILE"];
const source = statsFile !== undefined && statsFile !== "" ? statsFile : resolve(web, "fixtures/countries.json");
const target = resolve(web, "src/lib/country-stats/country-slugs.json");

// eslint-disable-next-line security/detect-non-literal-fs-filename -- the fixture, or a build-time path set by the deploy workflow
const file = JSON.parse(readFileSync(source, "utf8")) as { countries: Country[] };
const table = `${JSON.stringify(
  file.countries.map((c) => ({ iso2: c.iso2, slugs: { en: c.slugs.en, es: c.slugs.es, pt: c.slugs.pt } })),
  null,
  2,
)}\n`;
let current = "";
try {
  current = readFileSync(target, "utf8");
} catch {
  // Not generated yet (a fresh clone).
}
if (current !== table) {
  writeFileSync(target, table);
  process.stdout.write(`write-country-slugs: ${String(file.countries.length)} countries from ${source}\n`);
}
