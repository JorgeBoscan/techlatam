// Writes src/lib/salary-periods.json, the website's copy of internal/profile/salary_periods.json (v0-37): the period
// synonyms (en, es, pt) the server maps to month, year or hour on every profile write, so the Profile form maps a
// stored value the same way when it loads. The Go file is the one place the list is written. The output is generated
// and git-ignored, written by `npm run write:generated` before every build, dev, lint and test, and rewritten only
// when it changes.
//
// Usage: node scripts/write-salary-periods.ts
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const web = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const source = resolve(web, "../internal/profile/salary_periods.json");
const target = resolve(web, "src/lib/salary-periods.json");

const periods = JSON.parse(readFileSync(source, "utf8")) as Record<string, unknown>;
const ok = Object.values(periods).every((v) => Array.isArray(v) && v.every((s) => typeof s === "string"));
if (!ok || Object.keys(periods).length === 0) throw new Error("salary_periods.json is not a map of string lists");
const json = `${JSON.stringify(periods, null, 2)}\n`;
if (!existsSync(target) || readFileSync(target, "utf8") !== json) writeFileSync(target, json);
