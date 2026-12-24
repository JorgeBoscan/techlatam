// The browser's calls for live public numbers: the same-origin `/v1/public/countries` and `/v1/public/coverage`
// (CloudFront routes each to the API on deployed sites; `next dev` and the e2e static server answer 404). Not
// api-client, which is cross-origin. Every failure is `null`, so the page keeps the numbers it was built with and shows
// no error.
import { type CoverageFile, validateCoverageFile } from "./coverage";
import type { CountriesFile, ValidCountriesFile } from "./types";
import { validateConfig, validateCountriesFile } from "./validate";

const COUNTRIES_PATH = "/v1/public/countries";
const COVERAGE_PATH = "/v1/public/coverage";
const TIMEOUT_MS = 3000;

/** The document at `path` when `isValid` accepts it, else null on any failure (network, timeout, not 200, not JSON, not valid). */
async function load<T>(path: string, isValid: (data: unknown) => boolean): Promise<T | null> {
  try {
    const response = await fetch(path, { credentials: "same-origin", signal: AbortSignal.timeout(TIMEOUT_MS) });
    if (response.status !== 200) {
      return null;
    }
    const data: unknown = await response.json();
    return isValid(data) ? (data as T) : null;
  } catch {
    return null;
  }
}

const validCountries = (data: unknown): boolean =>
  validateCountriesFile(data).length === 0 && validateConfig(data as CountriesFile).length === 0;

let pending: Promise<ValidCountriesFile | null> | undefined;
let pendingCoverage: Promise<CoverageFile | null> | undefined;

/** The live countries document, or null on any failure (network, timeout, not 200, not JSON, not valid). One call per page load. */
export function fetchLiveCountries(): Promise<ValidCountriesFile | null> {
  pending ??= load<ValidCountriesFile>(COUNTRIES_PATH, validCountries);
  return pending;
}

/** The live coverage document (coverage.v1), with the same rules as `fetchLiveCountries`. One call per page load. */
export function fetchLiveCoverage(): Promise<CoverageFile | null> {
  pendingCoverage ??= load<CoverageFile>(COVERAGE_PATH, (data) => validateCoverageFile(data).length === 0);
  return pendingCoverage;
}

/** Forgets the shared calls; for tests only. */
export function resetLiveCountries(): void {
  pending = undefined;
  pendingCoverage = undefined;
}
