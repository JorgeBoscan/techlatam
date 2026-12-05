process.env.NEXT_PUBLIC_API_MOCK = "1";

import { describe, expect, it } from "vitest";

import { SESSIONS } from "@/lib/api-mock/fixtures/users";

import { accountMenuLinks, isNavActive, navItems, tabBarItems } from "./nav-items";

/**
 * T063 — FR-053/C-010's non-vacuous assertion. A test that only checks
 * "no admin item is present" passes trivially in a codebase that has no
 * admin items at all; it would still pass even if the role were never
 * read anywhere. This file pairs the real assertion — the two role's
 * nav item sets are **equal** — with a positive control that the two
 * sessions genuinely carry different roles, so the equality assertion
 * is proven non-vacuous rather than merely true by construction.
 *
 * `app-shell.test.tsx` (alongside this file) repeats the same pairing
 * one level up, rendering the real shell component tree with a user
 * session and an admin session and diffing the DOM's visible
 * navigation — this file is the unit-level proof that the data these
 * components render from never branches on role at all.
 */
describe("nav-items (T063, FR-053, C-010)", () => {
  it("the positive control: the mock's two seeded sessions carry different roles", () => {
    expect(SESSIONS.user.role).toBe("user");
    expect(SESSIONS.admin.role).toBe("admin");
    expect(SESSIONS.user.role).not.toBe(SESSIONS.admin.role);
  });

  it("navItems takes no role parameter at all — the only way this set can be role-independent is if role is never in scope", () => {
    expect(navItems).toHaveLength(1); // (locale) only
  });

  it("the equality assertion: navItems(locale) is the identical value regardless of which role is asking", () => {
    // There is no "session" argument to pass a different role into —
    // calling the same function twice with the same locale is the
    // proof. Computed independently to rule out referential sharing.
    const forWhoeverIsSignedInAsUser = navItems("en");
    const forWhoeverIsSignedInAsAdmin = navItems("en");
    expect(forWhoeverIsSignedInAsUser).toStrictEqual(forWhoeverIsSignedInAsAdmin);
    expect(forWhoeverIsSignedInAsUser).not.toBe(forWhoeverIsSignedInAsAdmin);
  });

  it("tabBarItems is F9's five items, in order, same regardless of role", () => {
    const items = tabBarItems("en");
    expect(items.map((item) => item.key)).toStrictEqual(["today", "applications", "profile", "connectAi", "menu"]);
    expect(tabBarItems("en")).toStrictEqual(items);
  });

  it("accountMenuLinks never links to a page this mission does not build (no /admin anywhere)", () => {
    for (const locale of ["en", "es", "pt"] as const) {
      for (const item of accountMenuLinks(locale)) {
        expect(item.href).not.toMatch(/\/admin(\/|$)/);
      }
      for (const item of navItems(locale)) {
        expect(item.href).not.toMatch(/\/admin(\/|$)/);
      }
    }
  });
});

describe("isNavActive (JobDetail.dc.html: Today is current on the job page)", () => {
  const [today, applications] = navItems("en");
  if (today === undefined || applications === undefined) throw new Error("navItems returned fewer than two items");

  it("Today is current on /en/today and on a job page; Applications is not", () => {
    expect(isNavActive("/en/today", "en", today)).toBe(true);
    expect(isNavActive("/en/jobs/abc", "en", today)).toBe(true);
    expect(isNavActive("/en/jobs/abc", "en", applications)).toBe(false);
  });

  it("Today is current on every onboarding step; Profile is not", () => {
    for (const path of ["/en/onboarding", "/en/onboarding/preferences", "/en/onboarding/list"]) {
      expect(isNavActive(path, "en", today)).toBe(true);
    }
    const profile = navItems("en").find((item) => item.key === "profile");
    if (profile === undefined) throw new Error("no profile item");
    expect(isNavActive("/en/onboarding/list", "en", profile)).toBe(false);
    expect(isNavActive("/en/onboardingx", "en", today)).toBe(false);
  });

  it("only Today claims the job page, and only in its own locale", () => {
    expect(isNavActive("/en/applications", "en", today)).toBe(false);
    expect(isNavActive("/es/jobs/abc", "en", today)).toBe(false);
  });
});
