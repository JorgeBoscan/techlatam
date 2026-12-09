import { describe, expect, it } from "vitest";

import { checkField, EMPTY_VALUES, isAcceptableUrl, validateAddJob } from "./validate";

describe("the link", () => {
  it.each(["https://example.org/jobs/1", "https://jobs.example.org/a?b=c#d", "HTTPS://Example.ORG/x"])(
    "accepts %s",
    (url) => {
      expect(isAcceptableUrl(url)).toBe(true);
    },
  );

  it.each([
    "http://example.org/jobs/1",
    "ftp://example.org/x",
    "javascript:alert(1)",
    "https://127.0.0.1/x",
    "https://10.0.0.5/x",
    "https://127.1/x",
    "https://0x7f.0.0.1/x",
    "https://2130706433/x",
    "https://example.123/x",
    "https://example.0xff/x",
    "https://[::1]/x",
    "https://localhost/x",
    "https://app.localhost/x",
    "https://intranet/x",
    "https://user:pass@example.org/x",
    "example.org/jobs",
    "not a url",
  ])("refuses %s", (url) => {
    expect(isAcceptableUrl(url)).toBe(false);
    expect(checkField("url", url)).toBe("invalid_url");
  });
});

describe("the fields", () => {
  it("require the link, company and title, and only those", () => {
    expect(validateAddJob(EMPTY_VALUES)).toEqual({ url: "required", company: "required", title: "required" });
    expect(checkField("company", "   ")).toBe("required");
  });

  it("cap each field at the contract's length, counted after trimming", () => {
    expect(checkField("company", "x".repeat(200))).toBeUndefined();
    expect(checkField("company", ` ${"x".repeat(200)} `)).toBeUndefined();
    expect(checkField("company", "x".repeat(201))).toBe("too_long");
    expect(checkField("location", "x".repeat(201))).toBe("too_long");
    expect(checkField("salary", "x".repeat(201))).toBe("too_long");
    expect(checkField("notes", "x".repeat(2000))).toBeUndefined();
    expect(checkField("notes", "x".repeat(2001))).toBe("too_long");
    expect(checkField("url", `https://example.org/${"x".repeat(2000)}`)).toBe("too_long");
    expect(checkField("url", `https://example.org/${"x".repeat(1980)}`)).toBeUndefined();
  });

  it("leave the optional ones empty without an error", () => {
    const ok = { ...EMPTY_VALUES, url: "https://example.org/1", company: "Acme", title: "Engineer" };
    expect(validateAddJob(ok)).toEqual({});
  });
});
