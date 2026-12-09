import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

// Himalayas' API terms forbid passing its jobs to Google Jobs or other boards "including through JobPosting
// structured data" (PRD §8.3), and public pages show no job at all (F19). So no source file may build a JobPosting.
const JOB_POSTING = /["']JobPosting["']/;

function sourceFiles(dir: string): string[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is src or one of its folders.
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sourceFiles(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name) ? [path] : [];
  });
}

describe("no page emits JobPosting structured data", () => {
  it.each(sourceFiles("src"))("%s", (file) => {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes from walking src.
    expect(readFileSync(file, "utf8")).not.toMatch(JOB_POSTING);
  });
});
