import { describe, expect, it } from "vitest";

import { sanitizeReturnPath } from "./return-path";

/**
 * T062 edge case: `?return=` is visitor-controlled input. An open
 * redirect (an absolute URL, a `//`-prefixed protocol-relative URL, a
 * different locale's path) must fall back to Today rather than be
 * followed.
 */
describe("sanitizeReturnPath", () => {
  it("accepts a same-locale absolute path", () => {
    expect(sanitizeReturnPath("/en/applications", "en")).toBe("/en/applications");
  });

  it("keeps the query string of a same-locale path (the consent page needs its request id)", () => {
    expect(sanitizeReturnPath("/en/oauth?request=abc-123", "en")).toBe("/en/oauth?request=abc-123");
  });

  it("still refuses an off-site address that arrives with a query", () => {
    expect(sanitizeReturnPath("//evil.example/?request=1", "en")).toBe("/en/today");
    expect(sanitizeReturnPath("https://evil.example/en/oauth?request=1", "en")).toBe("/en/today");
  });

  it("falls back to Today when the path is missing", () => {
    expect(sanitizeReturnPath(null, "en")).toBe("/en/today");
    expect(sanitizeReturnPath(undefined, "en")).toBe("/en/today");
  });

  it("rejects an absolute URL (open-redirect attempt)", () => {
    expect(sanitizeReturnPath("https://evil.example/", "en")).toBe("/en/today");
  });

  it("rejects a protocol-relative URL", () => {
    expect(sanitizeReturnPath("//evil.example/", "en")).toBe("/en/today");
  });

  it("rejects a path for a different locale", () => {
    expect(sanitizeReturnPath("/es/applications", "en")).toBe("/en/today");
  });

  it("rejects javascript: and other non-path values", () => {
    expect(sanitizeReturnPath("javascript:alert(1)", "en")).toBe("/en/today");
  });
});
