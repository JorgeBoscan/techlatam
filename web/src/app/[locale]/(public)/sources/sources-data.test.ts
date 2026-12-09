import { readdirSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

import { JOB_SOURCES } from "./sources-data";

// The public Sources page and Coverage's row names come from JOB_SOURCES, so it must list exactly the sources the
// service reads: one per adapter package in internal/source (v0-29). A source with no adapter is a public claim the
// product does not keep.
const ADAPTERS = resolve(__dirname, "../../../../../../internal/source");

describe("JOB_SOURCES", () => {
  it("lists exactly the sources with an adapter, by their settings key", () => {
    const adapters = readdirSync(ADAPTERS, { withFileTypes: true })
      .filter((entry) => entry.isDirectory() && entry.name !== "sourcetest")
      .map((entry) => entry.name);
    const byName = (a: string, b: string): number => a.localeCompare(b);
    const keys = JOB_SOURCES.map((source) => source.key);
    keys.sort(byName);
    adapters.sort(byName);
    expect(keys).toEqual(adapters);
  });
});
