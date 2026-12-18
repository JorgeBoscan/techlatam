import { describe, expect, it } from "vitest";

import robots from "./robots";

/**
 * WP23/T084-T086 ("My applications"): F19 says an application record
 * (job-specific, user-owned) must never be a public search surface.
 * `(app)/layout.tsx`'s `noindex, nofollow` metadata already covers the
 * route; this proves the crawler-level backstop (`robots.txt`'s
 * disallow rule) covers it too — a user agent that decides whether to
 * even fetch a page from `robots.txt` alone would otherwise still be
 * told to crawl `/applications`.
 */
describe("robots() (T055, extended for applications per WP23)", () => {
  it("disallows /applications for every locale prefix, same as the other signed-in routes", () => {
    const result = robots();
    const disallow = Array.isArray(result.rules)
      ? result.rules.flatMap((r) => r.disallow ?? [])
      : (result.rules.disallow ?? []);

    expect(disallow).toContain("/*/applications");
  });

  it("still disallows every previously-covered signed-in segment (no accidental narrowing)", () => {
    const result = robots();
    const disallow = Array.isArray(result.rules)
      ? result.rules.flatMap((r) => r.disallow ?? [])
      : (result.rules.disallow ?? []);

    for (const segment of [
      "jobs",
      "today",
      "onboarding",
      "profile",
      "settings",
      "privacy-center",
      "connect",
      "account-deleted",
      "account-suspended",
    ]) {
      expect(disallow).toContain(`/*/${segment}`);
    }
  });
});
