// Which coverage file the Coverage page is built from. Build-time only (the page is a static export), so
// this module may read the filesystem; keep it out of client components (`coverage.ts` stays pure).
//
//   - COVERAGE_STATS_FILE set: the file `cmd/stats coverage -out` wrote for this environment. A deploy build
//     sets it (.github/workflows/deploy-*.yml), so the live site shows real counts.
//   - DEPLOY_BUILD=1 without it: the build fails. A deploy never falls back to the invented fixture; with no
//     data in the database, cmd/stats writes an empty file and the page's empty state ships.
//   - Neither: the committed fixture (local, test and e2e builds). COVERAGE_FIXTURE=empty picks the empty one.
import { readFileSync } from "node:fs";

import emptyCoverageData from "../../../fixtures/coverage.empty.json";
import coverageData from "../../../fixtures/coverage.json";
import { type Coverage, loadCoverage } from "./coverage";

export function coverage(): Coverage {
  const statsFile = process.env["COVERAGE_STATS_FILE"];
  if (statsFile) {
    // A path from the build's own environment (the deploy workflow), never from a request.
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- build-time path set by the deploy workflow
    return loadCoverage(JSON.parse(readFileSync(statsFile, "utf8")));
  }
  if (process.env.DEPLOY_BUILD === "1") {
    throw new Error(
      "DEPLOY_BUILD=1 needs COVERAGE_STATS_FILE (the file `stats coverage -out` wrote); a deploy never ships the fixture",
    );
  }
  return loadCoverage(process.env["COVERAGE_FIXTURE"] === "empty" ? emptyCoverageData : coverageData);
}
