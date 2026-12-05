// The globe's colours come from the theme at runtime: the CSS variables of
// src/styles/colors.css, read with getComputedStyle, so a theme switch recolours
// the globe and this file holds no colour value.

export type Rgb = readonly [number, number, number];
export interface GlobePalette {
  readonly land: Rgb;
  readonly accent: Rgb;
  readonly head: Rgb;
}

const UNKNOWN: Rgb = [0, 0, 0];

/** A hex colour (3 or 6 digits) or a functional rgb colour, to 0..1 channels; all zero when it is neither. */
export function parseCssColor(value: string): Rgb {
  const v = value.trim().toLowerCase();
  const long = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/.exec(v);
  if (long) {
    return [parseInt(long[1] ?? "0", 16) / 255, parseInt(long[2] ?? "0", 16) / 255, parseInt(long[3] ?? "0", 16) / 255];
  }
  const short = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/.exec(v);
  if (short) {
    return [
      (parseInt(short[1] ?? "0", 16) * 17) / 255,
      (parseInt(short[2] ?? "0", 16) * 17) / 255,
      (parseInt(short[3] ?? "0", 16) * 17) / 255,
    ];
  }
  const fn = /^rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)/.exec(v);
  return fn ? [Number(fn[1]) / 255, Number(fn[2]) / 255, Number(fn[3]) / 255] : UNKNOWN;
}

/** Dark theme: the `.dark` class, or the system setting when no explicit `.light` choice was made. */
function isDark(): boolean {
  const root = document.documentElement.classList;
  return (
    root.contains("dark") || (!root.contains("light") && window.matchMedia("(prefers-color-scheme: dark)").matches)
  );
}

/**
 * The design's globe palette, by token. Accent is the accent text colour (the
 * brand colour in light, the lighter one in dark); the travelling head of a
 * route is the deep accent in light and the page text colour in dark.
 */
export function readGlobePalette(el: Element): GlobePalette {
  const style = getComputedStyle(el);
  const read = (name: string): Rgb => parseCssColor(style.getPropertyValue(name));
  return {
    land: read("--color-globe-land"),
    accent: read("--color-accent-text"),
    head: read(isDark() ? "--color-text" : "--color-accent-deep"),
  };
}
