import { describe, expect, it } from "vitest";

import { generateStaticParams, metadata } from "./layout";

/**
 * T062: `noindex, nofollow` set once on the group layout so no nested
 * page under `(app)/` can forget it (NFR-011). No page exists under
 * this group yet in this lane (WP13 onward own their own
 * `(app)/<route>/page.tsx`), so a build-output grep for `noindex`
 * cannot run meaningfully here — this is the mechanism-level proof
 * instead; see this WP's handover note.
 */
describe("(app)/layout.tsx metadata (T062, NFR-011)", () => {
  it("sets noindex, nofollow", () => {
    expect(metadata.robots).toStrictEqual({ index: false, follow: false });
  });

  it("generates static params for all three locales, matching the other [locale] groups", () => {
    expect(generateStaticParams()).toStrictEqual([{ locale: "en" }, { locale: "es" }, { locale: "pt" }]);
  });
});
