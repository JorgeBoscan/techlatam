import { describe, expect, it } from "vitest";

import { formatCell, formatDate, formatNumber, formatPercent } from "./format";

describe("formatCell", () => {
  it("writes a count like a number and a hidden one as <k", () => {
    expect(formatCell("en", 1234)).toBe("1,234");
    expect(formatCell("en", { lt: 5 })).toBe("<5");
  });
});

describe("formatNumber", () => {
  it("uses a comma decimal separator for es and pt, a period for en", () => {
    expect(formatNumber("en", 1234.5)).toBe("1,234.5");
    expect(formatNumber("es", 1234.5)).toBe("1234,5");
    expect(formatNumber("pt", 1234.5)).toBe("1.234,5");
  });
});

describe("formatPercent", () => {
  it("formats a fraction as a percentage per locale", () => {
    expect(formatPercent("en", 0.5)).toBe("50%");
    expect(formatPercent("es", 0.5)).toMatch(/50\s?%/);
  });
});

describe("formatDate", () => {
  it("produces a locale-appropriate date string", () => {
    const date = new Date(Date.UTC(2026, 0, 15));
    expect(formatDate("en", date, { timeZone: "UTC" })).toBe("1/15/2026");
    expect(formatDate("es", date, { timeZone: "UTC" })).toBe("15/1/2026");
    expect(formatDate("pt", date, { timeZone: "UTC" })).toBe("15/01/2026");
  });
});
