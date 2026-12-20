process.env.NEXT_PUBLIC_API_MOCK = "1";

import { describe, expect, it } from "vitest";

import { SESSIONS } from "@/lib/api-mock/fixtures/users";

import {
  accountMenuLinks,
  drawerMenuLinks,
  isNavActive,
  maintenanceMenuLinks,
  navItems,
  routeTitle,
  tabBarItems,
} from "./nav-items";

/**
 * The role-dependence of the nav is exactly one item: "Admin (admins only)" in the account menu and the phone drawer
 * (Admin.dc.html). The header links and the tab bar never depend on the role. The server still refuses every
 * `/v1/admin/*` call from a user (the menu entry is a convenience, never the guard).
 */
describe("nav-items (FR-053, v0-21 admin entry)", () => {
  it("the positive control: the mock's two seeded sessions carry different roles", () => {
    expect(SESSIONS.user.role).toBe("user");
    expect(SESSIONS.admin.role).toBe("admin");
  });

  it("navItems takes no role parameter: the header links and the tab bar are the same for every role", () => {
    expect(navItems).toHaveLength(1); // (locale) only
    expect(tabBarItems("en").map((item) => item.key)).toStrictEqual(["today", "applications", "profile", "connectAi"]);
  });

  it("the account menu of a user has no Admin item", () => {
    for (const locale of ["en", "es", "pt"] as const) {
      expect(accountMenuLinks(locale, "user").map((item) => item.key)).toStrictEqual([
        "settings",
        "privacyCenter",
        "faq",
      ]);
    }
  });

  it("the account menu's Privacy center goes to its own page in every language", () => {
    for (const locale of ["en", "es", "pt"] as const) {
      const item = accountMenuLinks(locale, "user").find((link) => link.key === "privacyCenter");
      expect(item?.href).toBe(`/${locale}/privacy-center`);
    }
  });

  it("the sets for a user and an admin differ by exactly the Admin item, which points at /admin", () => {
    for (const locale of ["en", "es", "pt"] as const) {
      const user = accountMenuLinks(locale, "user");
      const admin = accountMenuLinks(locale, "admin");
      const extra = admin.filter((item) => !user.some((other) => other.key === item.key));
      expect(extra).toHaveLength(1);
      expect(extra[0]?.key).toBe("admin");
      expect(extra[0]?.href).toBe(`/${locale}/admin`);
      expect(admin.filter((item) => item.key !== "admin")).toStrictEqual(user);
    }
  });

  it("no menu link goes to an admin sub-page (the overview is the one entry; the side nav reaches the rest)", () => {
    for (const locale of ["en", "es", "pt"] as const) {
      for (const item of [...accountMenuLinks(locale, "admin"), ...navItems(locale)]) {
        expect(item.href).not.toMatch(/\/admin\/./);
      }
    }
  });
});

describe("maintenanceMenuLinks (PRD 382, the pause allowlist)", () => {
  it("is Settings and Privacy center for a user, plus Admin for an admin, and never FAQ", () => {
    for (const locale of ["en", "es", "pt"] as const) {
      expect(maintenanceMenuLinks(locale, "user").map((item) => item.key)).toStrictEqual(["settings", "privacyCenter"]);
      expect(maintenanceMenuLinks(locale, "admin").map((item) => item.key)).toStrictEqual([
        "settings",
        "privacyCenter",
        "admin",
      ]);
    }
  });
});

describe("isNavActive (JobDetail.dc.html: Today is current on the job page)", () => {
  const [today, applications] = navItems("en");
  if (today === undefined || applications === undefined) throw new Error("navItems returned fewer than two items");

  it("the removed Menu tab is current nowhere: settings and admin make no tab bar item current", () => {
    for (const item of tabBarItems("en")) {
      expect(isNavActive("/en/settings", "en", item)).toBe(false);
      expect(isNavActive("/en/admin", "en", item)).toBe(false);
    }
  });

  it("Today is current on /en/today and on a job page; Applications is not", () => {
    expect(isNavActive("/en/today", "en", today)).toBe(true);
    expect(isNavActive("/en/jobs/abc", "en", today)).toBe(true);
    expect(isNavActive("/en/jobs/abc", "en", applications)).toBe(false);
  });

  it("Profile is current on every onboarding step; Today is not (maintainer, v0-29)", () => {
    const profile = navItems("en").find((item) => item.key === "profile");
    if (profile === undefined) throw new Error("no profile item");
    for (const path of ["/en/onboarding", "/en/onboarding/preferences", "/en/onboarding/list"]) {
      expect(isNavActive(path, "en", profile)).toBe(true);
      expect(isNavActive(path, "en", today)).toBe(false);
    }
    expect(isNavActive("/en/onboardingx", "en", profile)).toBe(false);
  });

  it("only Today claims the job page, and only in its own locale", () => {
    expect(isNavActive("/en/applications", "en", today)).toBe(false);
    expect(isNavActive("/es/jobs/abc", "en", today)).toBe(false);
  });

  it('the phone drawer adds "Add a job" after Privacy center, which the account dropdown does not have', () => {
    for (const locale of ["en", "es", "pt"] as const) {
      const keys = (links: { key: string }[]): string[] => links.map((item) => item.key);
      expect(keys(drawerMenuLinks(locale, "user"))).toStrictEqual(["settings", "privacyCenter", "addJob", "faq"]);
      expect(keys(drawerMenuLinks(locale, "admin"))).toStrictEqual([
        "settings",
        "privacyCenter",
        "addJob",
        "faq",
        "admin",
      ]);
      expect(drawerMenuLinks(locale, "user")[2]?.href).toBe(`/${locale}/add-job?from=today`);
      expect(keys(accountMenuLinks(locale, "user"))).not.toContain("addJob");
    }
  });

  it('the drawer\'s "Add a job" returns to Applications when opened there, and to Today everywhere else', () => {
    const href = (pathname: string): string | undefined => drawerMenuLinks("en", "user", pathname)[2]?.href;
    expect(href("/en/applications")).toBe("/en/add-job?from=applications");
    expect(href("/en/applications/")).toBe("/en/add-job?from=applications");
    expect(href("/en/today")).toBe("/en/add-job?from=today");
    expect(href("/en/settings")).toBe("/en/add-job?from=today");
  });
});

describe("routeTitle (the loading line's title, v1-28)", () => {
  it("names a route's own page, with or without a trailing slash, and nothing under it that has its own title", () => {
    expect(routeTitle("en", "/en/today")).toBe("Today");
    expect(routeTitle("en", "/en/applications/")).toBe("My applications");
    expect(routeTitle("en", "/en/ai-run")).toBe("Monthly AI run");
    expect(routeTitle("en", "/en/jobs")).toBeUndefined();
    expect(routeTitle("en", "/en/onboarding")).toBeUndefined();
    expect(routeTitle("en", "/en/settings")).toBeUndefined();
  });
});
