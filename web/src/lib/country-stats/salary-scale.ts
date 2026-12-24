import type { BandRange } from "@/lib/country-stats/types";

export interface SalaryBar {
  readonly key: string;
  readonly p25: number;
  readonly p75: number;
  /** Where the bar starts and ends on the shared scale, 0-100. */
  readonly start: number;
  readonly end: number;
}

export interface SalaryScale {
  readonly min: number;
  readonly max: number;
  readonly bars: readonly SalaryBar[];
}

const round = (value: number): number => Math.round(value * 10) / 10;

/**
 * One row per band present in `bands`, in `order` (the figures file's `seniority_bands` order), each bar drawn from
 * its p25 to its p75 on a scale shared by all rows: the smallest p25 to the largest p75 of the bands shown. A band
 * the file does not carry is never drawn. With every value equal there is nothing to scale, so each bar fills it.
 */
export function salaryScale(bands: Readonly<Record<string, BandRange>>, order: readonly string[]): SalaryScale {
  const shown = order.flatMap((key) => {
    // eslint-disable-next-line security/detect-object-injection -- key comes from the file's own seniority_bands, never a request.
    const band = bands[key];
    return band === undefined ? [] : [{ key, p25: band.p25, p75: band.p75 }];
  });
  const min = Math.min(...shown.map((b) => b.p25));
  const max = Math.max(...shown.map((b) => b.p75));
  const span = max - min;
  return {
    min,
    max,
    bars: shown.map((b) => ({
      ...b,
      start: span === 0 ? 0 : round(((b.p25 - min) / span) * 100),
      end: span === 0 ? 100 : round(((b.p75 - min) / span) * 100),
    })),
  };
}
