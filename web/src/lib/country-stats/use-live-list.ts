"use client";

import { useEffect, useState } from "react";

import type { CoverageFile } from "./coverage";
import { fetchLiveCountries, fetchLiveCoverage } from "./live";
import { usableLiveList } from "./live-merge";
import type { ValidCountriesFile } from "./types";

// The index, the landing strip and the Coverage page are built with their numbers in the HTML. After hydration they
// ask for the live answer (live.ts) and draw again from it when it is valid and strictly newer than the document the
// build used (live-merge.ts); every other outcome returns null and the build's HTML stays untouched. One request per
// answer per page load (live.ts shares it). Company names are never in this bundle.

function useLive<T extends { readonly generated: string }>(
  fetchLive: () => Promise<T | null>,
  generated: string,
): T | null {
  const [live, setLive] = useState<T | null>(null);
  useEffect(() => {
    let current = true;
    void fetchLive().then((file) => {
      if (current && file !== null) {
        setLive(usableLiveList(file, generated));
      }
    });
    return () => {
      current = false;
    };
  }, [fetchLive, generated]);
  return live;
}

/** The live countries answer when it is strictly newer than `generated` (the build's countries day), else null. */
export const useLiveCountries = (generated: string): ValidCountriesFile | null =>
  useLive(fetchLiveCountries, generated);

/** The live coverage answer when it is strictly newer than `generated` (the build's coverage day), else null. */
export const useLiveCoverage = (generated: string): CoverageFile | null => useLive(fetchLiveCoverage, generated);
