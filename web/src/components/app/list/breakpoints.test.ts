import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

// The phone/desktop switch is at 641 px (a phone is up to 640): Tailwind's `sm:` starts at 640, so it is still phone.
// The codebase writes `min-[641px]:` instead.
const ROOTS = ["src/components/app/list", "src/app/[locale]/(app)/today"];
// The job detail files are WP08's; these are the card's.
const JOB_FILES = ["job-card.tsx", "job-card-actions.tsx", "job-score.tsx", "source-badge.tsx"].map((name) =>
  join("src/components/app/job", name),
);
const DEFAULT_BREAKPOINT = /(^|[\s"'`])(?:max-)?(?:sm|md|lg|xl|2xl):/;

function sourceFiles(dir: string): string[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is one of the fixed ROOTS above.
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sourceFiles(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name) ? [path] : [];
  });
}

describe("Today's files use the 641 px breakpoint, never Tailwind's 640 px `sm:`", () => {
  it.each([...ROOTS.flatMap(sourceFiles), ...JOB_FILES])("%s", (file) => {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes from the fixed ROOTS and JOB_FILES.
    expect(readFileSync(file, "utf8")).not.toMatch(DEFAULT_BREAKPOINT);
  });
});
