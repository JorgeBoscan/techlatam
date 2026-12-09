import { inLatam } from "./hero/globe-data";

/**
 * South America in degrees [west, east, south, north] and the grid step on each axis: 40 × 47 cells, the
 * silhouette MainBg.dc.html's `.tl-map` draws (a dot about 5 units across on an 8-unit grid).
 */
const BOX = { west: -81, east: -35, south: -55.5, north: 12.5 } as const;
const COLS = 40;
const ROWS = 47;
export const MAP_CELL = 8;

export interface LatamDots {
  readonly dots: readonly (readonly [number, number])[];
  readonly width: number;
  readonly height: number;
  readonly project: (lon: number, lat: number) => readonly [number, number];
}

/**
 * The landing's faint South America dot map: a grid kept where the point falls inside the hero globe's Latin
 * America outline. Runs at build time only (the countries band is a server component of the static export),
 * so the browser gets a finished SVG.
 */
export function latamDots(): LatamDots {
  const lonStep = (BOX.east - BOX.west) / COLS;
  const latStep = (BOX.north - BOX.south) / ROWS;
  const project = (lon: number, lat: number): readonly [number, number] => [
    ((lon - BOX.west) / lonStep) * MAP_CELL,
    ((BOX.north - lat) / latStep) * MAP_CELL,
  ];
  const dots: (readonly [number, number])[] = [];
  for (let row = 0; row < ROWS; row++) {
    for (let col = 0; col < COLS; col++) {
      if (inLatam(BOX.west + (col + 0.5) * lonStep, BOX.north - (row + 0.5) * latStep)) {
        dots.push([(col + 0.5) * MAP_CELL, (row + 0.5) * MAP_CELL]);
      }
    }
  }
  return { dots, width: COLS * MAP_CELL, height: ROWS * MAP_CELL, project };
}
