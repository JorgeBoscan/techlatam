"use client";

import { useEffect, useState } from "react";

import { fetchLiveCountries } from "@/lib/country-stats/live";
import { usableLive } from "@/lib/country-stats/live-merge";
import type { ValidCountriesFile } from "@/lib/country-stats/types";

// A country page and a country by job type page (F19) are built with their numbers in the HTML. After hydration they
// ask for the live answer (live.ts) and, when it is valid, strictly newer than the build and has the page's own
// country (and job type), the page's components draw again from the answer: numbers, rows, order, sections and the
// "Last update" day (maintainer, 2026-12-24). Every other outcome returns null and the build's HTML stays untouched:
// no error, no spinner. Company names are never in this bundle; they come only from the answer at run time.

/** The live file to draw the page from, or null to keep the HTML as built. `generated` is the build's `generated` day. */
export function useLiveFile(generated: string, iso2: string, role?: string): ValidCountriesFile | null {
  const [live, setLive] = useState<ValidCountriesFile | null>(null);
  useEffect(() => {
    let current = true;
    void fetchLiveCountries().then((file) => {
      if (current && file !== null) {
        setLive(usableLive(file, generated, iso2, role));
      }
    });
    return () => {
      current = false;
    };
  }, [generated, iso2, role]);
  return live;
}
