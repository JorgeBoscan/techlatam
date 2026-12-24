// Writes src/lib/country-stats/country-slugs.json and role-slugs.json, the client-side tables of the pages this build
// has: the locale menu maps routes with them and the live country pages link only to a page listed here (country-routes.ts), from the countries file this build uses: COUNTRIES_STATS_FILE when set (a
// deploy build, the file `stats countries` wrote), the fixture otherwise. Only iso2, slugs and whether the country has its introduction, so no number or
// company name reaches a client bundle (role-slugs.json holds only each job type's key and slugs). The table is generated and git-ignored, so a deploy build leaves the
// checkout clean: `npm run build`, `build:e2e`, `build:e2e-real`, `dev`, `lint` and `test` write it first. It is
// rewritten only when it changes, so a running dev server is not reloaded for nothing.
//
// Usage: node scripts/write-country-slugs.ts
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

interface Slugs {
  en: string;
  es: string;
  pt: string;
}
interface Country {
  iso2: string;
  slugs: Slugs;
}
interface RoleFamily {
  key: string;
  slugs: Slugs;
}

const web = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const statsFile = process.env["COUNTRIES_STATS_FILE"];
const source = statsFile !== undefined && statsFile !== "" ? statsFile : resolve(web, "fixtures/countries.json");
const dir = resolve(web, "src/lib/country-stats");

// eslint-disable-next-line security/detect-non-literal-fs-filename -- the fixture, or a build-time path set by the deploy workflow
const file = JSON.parse(readFileSync(source, "utf8")) as { countries: Country[]; role_families: RoleFamily[] };
/** Mirrors `hasIntro` (validate-intro.ts): a non-empty introduction in all three languages. This script is plain Node, so it cannot import it. */
function hasIntro(iso2: string): boolean {
  return (["en", "es", "pt"] as const).every((lang) => {
    const path = resolve(web, "content/countries", `${iso2}.${lang}.md`);
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- iso2 comes from the countries file, lang from the tuple above.
    return existsSync(path) && readFileSync(path, "utf8").trim().length > 0;
  });
}
const pick = ({ en, es, pt }: Slugs): Slugs => ({ en, es, pt });

function write(name: string, rows: unknown[]): void {
  const target = resolve(dir, name);
  const table = `${JSON.stringify(rows, null, 2)}\n`;
  let current = "";
  try {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- target is a fixed file name inside this script's own folder.
    current = readFileSync(target, "utf8");
  } catch {
    // Not generated yet (a fresh clone).
  }
  if (current !== table) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- same as above.
    writeFileSync(target, table);
    process.stdout.write(`write-country-slugs: ${name}, ${String(rows.length)} rows from ${source}\n`);
  }
}

write(
  "country-slugs.json",
  file.countries.map((c) => ({ iso2: c.iso2, slugs: pick(c.slugs), intro: hasIntro(c.iso2) })),
);
write(
  "role-slugs.json",
  file.role_families.map((r) => ({ key: r.key, slugs: pick(r.slugs) })),
);
