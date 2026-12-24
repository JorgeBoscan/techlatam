// The browser's one call for live country numbers: the same-origin `/v1/public/countries` (CloudFront routes it to the
// API on deployed sites; `next dev` and the e2e static server answer 404). Not api-client, which is cross-origin.
// Every failure is `null`, so the page keeps the numbers it was built with and shows no error.
import type { CountriesFile, ValidCountriesFile } from "./types";
import { validateConfig, validateCountriesFile } from "./validate";

const PATH = "/v1/public/countries";
const TIMEOUT_MS = 3000;

async function load(): Promise<ValidCountriesFile | null> {
  try {
    const response = await fetch(PATH, { credentials: "same-origin", signal: AbortSignal.timeout(TIMEOUT_MS) });
    if (response.status !== 200) {
      return null;
    }
    const data: unknown = await response.json();
    if (validateCountriesFile(data).length > 0 || validateConfig(data as CountriesFile).length > 0) {
      return null;
    }
    return data as ValidCountriesFile;
  } catch {
    return null;
  }
}

let pending: Promise<ValidCountriesFile | null> | undefined;

/** The live countries document, or null on any failure (network, timeout, not 200, not JSON, not valid). One call per page load. */
export function fetchLiveCountries(): Promise<ValidCountriesFile | null> {
  pending ??= load();
  return pending;
}

/** Forgets the shared call; for tests only. */
export function resetLiveCountries(): void {
  pending = undefined;
}
