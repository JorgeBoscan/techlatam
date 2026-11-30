#!/usr/bin/env node
// ARCHITECTURE §12: "a CI check fails the build if any key is missing in
// any language." Compares the nested key sets of all locale files against
// each other and reports every direction a key can be missing in, not
// just one.

import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));

type LocaleValue = string | { [key: string]: LocaleValue };

export interface LocaleMismatch {
  key: string;
  missingFrom: string;
  presentIn: string;
}

/** Flattens a nested object into dotted key paths. */
function flattenKeys(obj: Record<string, LocaleValue>, prefix = ""): Set<string> {
  const keys = new Set<string>();
  for (const [key, value] of Object.entries(obj)) {
    const path = prefix === "" ? key : `${prefix}.${key}`;
    if (typeof value === "object") {
      for (const nested of flattenKeys(value, path)) {
        keys.add(nested);
      }
    } else {
      keys.add(path);
    }
  }
  return keys;
}

/** Locale name -> its flattened key set, loaded from a directory of `<name>.json` files. */
export function loadLocales(dir: string): Map<string, Set<string>> {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is always a path this script resolves itself (default or a CLI override), never external input
  const files = readdirSync(dir).filter((f) => f.endsWith(".json"));
  const locales = new Map<string, Set<string>>();
  for (const file of files) {
    const name = file.replace(/\.json$/, "");
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes only from our own readdirSync listing of dir, never external input
    const content = JSON.parse(readFileSync(join(dir, file), "utf8")) as Record<string, LocaleValue>;
    locales.set(name, flattenKeys(content));
  }
  return locales;
}

/** Every key in `keysA` that `keysB` lacks, reported as missing from `bName`. */
function missingKeys(keysA: Set<string>, keysB: Set<string>, aName: string, bName: string): LocaleMismatch[] {
  const mismatches: LocaleMismatch[] = [];
  for (const key of keysA) {
    if (!keysB.has(key)) {
      mismatches.push({ key, missingFrom: bName, presentIn: aName });
    }
  }
  return mismatches;
}

/** Compares every pair of locales in both directions and reports each missing key. */
export function findLocaleMismatches(locales: Map<string, Set<string>>): LocaleMismatch[] {
  const names = [...locales.keys()];
  const mismatches: LocaleMismatch[] = [];
  for (const a of names) {
    for (const b of names) {
      const keysA = locales.get(a);
      const keysB = locales.get(b);
      if (a === b || keysA === undefined || keysB === undefined) {
        continue;
      }
      mismatches.push(...missingKeys(keysA, keysB, a, b));
    }
  }
  return mismatches;
}

function main(): void {
  const dirArg = process.argv[2];
  const localesDir = dirArg === undefined ? resolve(scriptDir, "../src/locales") : resolve(scriptDir, "..", dirArg);
  const mismatches = findLocaleMismatches(loadLocales(localesDir));

  for (const m of mismatches) {
    console.error(`"${m.key}" is missing from ${m.missingFrom}.json (present in ${m.presentIn}.json)`);
  }

  if (mismatches.length > 0) {
    console.error(`\ncheck:locales found ${String(mismatches.length)} missing key(s).`);
    process.exit(1);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
