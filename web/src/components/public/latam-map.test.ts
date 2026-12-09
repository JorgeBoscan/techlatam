import { describe, expect, it } from "vitest";

import { latamDots } from "./latam-map";

describe("latamDots", () => {
  const { dots, width, height } = latamDots();

  it("fills the Latin America outline with a few hundred dots inside the view box", () => {
    expect(dots.length).toBeGreaterThan(800);
    expect(dots.length).toBeLessThan(1100);
    for (const [x, y] of dots) {
      expect(x).toBeGreaterThanOrEqual(0);
      expect(x).toBeLessThanOrEqual(width);
      expect(y).toBeGreaterThanOrEqual(0);
      expect(y).toBeLessThanOrEqual(height);
    }
  });

  it("is taller than wide, like the continent", () => {
    expect(height).toBeGreaterThan(width);
  });

  it("puts a dot near Santiago and none in the Pacific west of it", () => {
    const has = (x: number, y: number): boolean =>
      dots.some(([dx, dy]) => Math.abs(dx - x) < 6 && Math.abs(dy - y) < 6);
    const { project } = latamDots();
    const [sx, sy] = project(-70.6, -33.4);
    const [px, py] = project(-95, -33.4);
    expect(has(sx, sy)).toBe(true);
    expect(has(px, py)).toBe(false);
  });
});
