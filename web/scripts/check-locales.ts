#!/usr/bin/env node
// ARCHITECTURE §12: "a CI check fails the build if any key is missing in
// any language." Compares every namespace's key set across all three
// locales (WP04: locales moved from one flat file per locale to
// `<locale>/<namespace>.json`, so later work packages each own their
// own namespace files without colliding on one shared JSON file).
// Reports every direction a key can be missing in, not just one, fails
// on an extra key too, and fails if a namespace file is missing
// entirely from a locale.

import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));

type LocaleValue = string | { [key: string]: LocaleValue };

export interface KeyMismatch {
  namespace: string;
  key: string;
  missingFrom: string;
  presentIn: string;
}

export interface NamespaceMismatch {
  namespace: string;
  missingFrom: string;
  presentIn: readonly string[];
}

/**
 * Flattens a nested object into dotted key paths. An empty string is
 * treated as an absent translation (web/AGENTS.md: "every UI string" —
 * an empty string renders as nothing, which looks like a layout bug
 * rather than a missing translation, so it's excluded here rather than
 * counted as present).
 */
function flattenKeys(obj: Record<string, LocaleValue>, prefix = ""): Set<string> {
  const keys = new Set<string>();
  for (const [key, value] of Object.entries(obj)) {
    const path = prefix === "" ? key : `${prefix}.${key}`;
    if (typeof value === "object") {
      for (const nested of flattenKeys(value, path)) {
        keys.add(nested);
      }
    } else if (value !== "") {
      keys.add(path);
    }
  }
  return keys;
}

/** locale name -> namespace -> flattened key set, loaded from `<dir>/<locale>/<namespace>.json`. */
export function loadLocales(dir: string): Map<string, Map<string, Set<string>>> {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is always a path this script resolves itself (default or a CLI override), never external input
  const localeNames = readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name);

  const locales = new Map<string, Map<string, Set<string>>>();
  for (const localeName of localeNames) {
    const localeDir = join(dir, localeName);
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- localeDir comes only from our own readdirSync listing of dir, never external input
    const files = readdirSync(localeDir).filter((f) => f.endsWith(".json"));
    const namespaces = new Map<string, Set<string>>();
    for (const file of files) {
      const namespace = file.replace(/\.json$/, "");
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes only from our own readdirSync listing of localeDir, never external input
      const content = JSON.parse(readFileSync(join(localeDir, file), "utf8")) as Record<string, LocaleValue>;
      namespaces.set(namespace, flattenKeys(content));
    }
    locales.set(localeName, namespaces);
  }
  return locales;
}

/** Namespaces present in at least one locale but missing entirely from another. */
export function findNamespaceMismatches(
  locales: ReadonlyMap<string, ReadonlyMap<string, Set<string>>>,
): NamespaceMismatch[] {
  const allNamespaces = new Set<string>();
  for (const namespaces of locales.values()) {
    for (const namespace of namespaces.keys()) {
      allNamespaces.add(namespace);
    }
  }

  const mismatches: NamespaceMismatch[] = [];
  for (const namespace of allNamespaces) {
    const presentIn = [...locales.keys()].filter((locale) => locales.get(locale)?.has(namespace) === true);
    const missingFrom = [...locales.keys()].filter((locale) => !presentIn.includes(locale));
    for (const locale of missingFrom) {
      mismatches.push({ namespace, missingFrom: locale, presentIn });
    }
  }
  return mismatches;
}

interface LocalePair {
  namespace: string;
  keysA: Set<string>;
  keysB: Set<string>;
  aName: string;
  bName: string;
}

/** Every key in `keysA` that `keysB` lacks, reported as missing from `bName`. */
function missingKeys({ namespace, keysA, keysB, aName, bName }: LocalePair): KeyMismatch[] {
  const mismatches: KeyMismatch[] = [];
  for (const key of keysA) {
    if (!keysB.has(key)) {
      mismatches.push({ namespace, key, missingFrom: bName, presentIn: aName });
    }
  }
  return mismatches;
}

/**
 * Compares every pair of locales, in both directions, for every
 * namespace both of them have. Namespaces missing entirely from one
 * locale are reported separately by findNamespaceMismatches, not here
 * (comparing an absent namespace's keys would just restate the same
 * fact once per key).
 */
export function findKeyMismatches(locales: ReadonlyMap<string, ReadonlyMap<string, Set<string>>>): KeyMismatch[] {
  const localeNames = [...locales.keys()];
  const mismatches: KeyMismatch[] = [];
  for (const a of localeNames) {
    for (const b of localeNames) {
      if (a === b) {
        continue;
      }
      const namespacesA = locales.get(a);
      const namespacesB = locales.get(b);
      for (const [namespace, keysA] of namespacesA ?? []) {
        const keysB = namespacesB?.get(namespace);
        if (keysB === undefined) {
          continue;
        }
        mismatches.push(...missingKeys({ namespace, keysA, keysB, aName: a, bName: b }));
      }
    }
  }
  return mismatches;
}

function main(): void {
  const dirArg = process.argv[2];
  const localesDir = dirArg === undefined ? resolve(scriptDir, "../src/locales") : resolve(scriptDir, "..", dirArg);
  const locales = loadLocales(localesDir);

  const namespaceMismatches = findNamespaceMismatches(locales);
  for (const m of namespaceMismatches) {
    console.error(
      `namespace "${m.namespace}" is missing entirely from ${m.missingFrom} (present in: ${m.presentIn.join(", ")})`,
    );
  }

  const keyMismatches = findKeyMismatches(locales);
  for (const m of keyMismatches) {
    console.error(`"${m.namespace}.${m.key}" is missing from ${m.missingFrom} (present in ${m.presentIn})`);
  }

  const total = namespaceMismatches.length + keyMismatches.length;
  if (total > 0) {
    console.error(`\ncheck:locales found ${String(total)} problem(s).`);
    process.exit(1);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
