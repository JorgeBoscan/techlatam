import { hashKey } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";

import { keys } from "@/lib/queries/keys";

describe("query keys", () => {
  it("produces the same jobs.list key for omitted vs. explicit-default filters", () => {
    expect(keys.jobs.list({})).toEqual(keys.jobs.list({ status: "all", sort: "match" }));
  });

  it("produces the same jobs.list key regardless of property order", () => {
    // `toEqual` is property-order-insensitive for objects, so it would
    // pass even with no normalisation at all (review cycle 1, finding 5)
    // — assert on the hashed key TanStack actually uses to look up cache
    // entries instead.
    const a = keys.jobs.list({ status: "new", sort: "newest", q: "engineer" });
    const b = keys.jobs.list({ q: "engineer", sort: "newest", status: "new" });
    expect(hashKey(a)).toBe(hashKey(b));
  });

  it("produces the same jobs.list key for an array-valued filter in a different order (T029 edge case)", () => {
    const a = keys.jobs.list({ language: ["es", "en"] });
    const b = keys.jobs.list({ language: ["en", "es"] });
    expect(a).toEqual(b);
  });

  it("treats an empty array filter the same as an omitted one", () => {
    expect(keys.jobs.list({ language: [] })).toEqual(keys.jobs.list({}));
  });

  it("has_salary: true changes the jobs.list key; false and absent are the same key as none", () => {
    const none = hashKey(keys.jobs.list({}));
    expect(hashKey(keys.jobs.list({ has_salary: true }))).not.toBe(none);
    expect(hashKey(keys.jobs.list({ has_salary: false }))).toBe(none);
  });

  it("produces a different key for a genuinely different filter set", () => {
    expect(keys.jobs.list({ status: "new" })).not.toEqual(keys.jobs.list({ status: "saved" }));
    expect(keys.jobs.list({ work_mode: ["remote"] })).not.toEqual(keys.jobs.list({ work_mode: ["hybrid"] }));
  });

  it("gives jobs.detail a stable, id-scoped key", () => {
    expect(keys.jobs.detail("job-1")).toEqual(["jobs", "detail", "job-1"]);
    expect(keys.jobs.detail("job-1")).not.toEqual(keys.jobs.detail("job-2"));
  });

  it("normalises applications.list filters the same way (order and array order insensitive)", () => {
    const a = keys.applications.list({ status: ["offer", "applied"], showClosed: true });
    const b = keys.applications.list({ showClosed: true, status: ["applied", "offer"] });
    expect(hashKey(a)).toBe(hashKey(b));
  });

  it("keeps me.* keys stable and distinct from each other", () => {
    expect(keys.me.session()).toEqual(["me", "session"]);
    expect(keys.me.profile()).not.toEqual(keys.me.session());
    expect(keys.me.tokens()).not.toEqual(keys.me.preferences());
  });
});
