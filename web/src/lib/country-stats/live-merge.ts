// The browser's rule for a live answer (v1-64, maintainer 2026-12-24: everything on the page is dynamic). The caller
// has validated the document against countries.v1. It is used only when it is strictly newer than the build, has the
// page's own country (and, on a job type page, its job type); anything else keeps the HTML the build wrote. Which
// numbers, rows, order and sections the answer then draws is the page components' business, the same as the build's.
import type { ValidCountriesFile } from "./types";

/**
 * The live answer when it is strictly newer than the build's `builtGenerated` day, else null (equal or older keeps the
 * build). For a page that is not about one country: the index, the landing strip, the Coverage page. The caller has
 * validated the document. Used for the coverage answer too, which has a `generated` day of its own.
 */
export function usableLiveList<T extends { readonly generated: string }>(live: T, builtGenerated: string): T | null {
  return live.generated > builtGenerated ? live : null;
}

/** The live file when it replaces a page built on `builtGenerated` for `iso2` (and the job type `role`), else null. */
export function usableLive(
  live: ValidCountriesFile,
  builtGenerated: string,
  iso2: string,
  role?: string,
): ValidCountriesFile | null {
  const country = live.countries.find((c) => c.iso2 === iso2);
  // eslint-disable-next-line security/detect-object-injection -- role is the page's own job type, never a request.
  const hasRole = role === undefined || country?.roles[role] !== undefined;
  return country !== undefined && hasRole ? usableLiveList(live, builtGenerated) : null;
}
