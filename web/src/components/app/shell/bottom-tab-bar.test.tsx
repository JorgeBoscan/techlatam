import { render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { BottomTabBar } from "./bottom-tab-bar";

const route = vi.hoisted(() => ({ path: "/en/applications" }));

vi.mock("next/navigation", () => ({
  usePathname: () => route.path,
}));

/**
 * T061, changed 2026-12-10 (maintainer design decision, docs/DECISIONS.md): four phone tab-bar items, in order, links
 * only. The header's Menu button opens the phone menu, so the tab bar has no Menu of its own (Today.dc.html draws one).
 * The active tab is marked visually and via `aria-current`; the 44 px minimum target is checked by construction
 * (min-h-14 = 56px; jsdom does no layout).
 */
describe("BottomTabBar (T061)", () => {
  afterEach(() => {
    route.path = "/en/applications";
  });

  it("renders exactly four links in order and no button", () => {
    render(<BottomTabBar locale="en" />);
    const nav = screen.getByRole("navigation", { name: "Primary" });
    const links = within(nav)
      .getAllByRole("link")
      .map((el) => el.textContent);
    // Short labels (review cycle 1, item 5): see nav-items.ts's tabBarItems comment.
    expect(links).toStrictEqual(["Today", "Applications", "Profile", "Connect AI"]);
    expect(within(nav).queryAllByRole("button")).toHaveLength(0);
  });

  it("marks the active tab with aria-current, matching the current path", () => {
    render(<BottomTabBar locale="en" />);
    const active = screen.getByRole("link", { name: "Applications" });
    expect(active.getAttribute("aria-current")).toBe("page");
    const inactive = screen.getByRole("link", { name: "Today" });
    expect(inactive.getAttribute("aria-current")).toBeNull();
  });

  it("every tab's touch target is at least 44px tall by construction (min-h-14 = 56px) and shares the width", () => {
    render(<BottomTabBar locale="en" />);
    const nav = screen.getByRole("navigation", { name: "Primary" });
    for (const target of within(nav).getAllByRole("link")) {
      expect(target.className).toContain("min-h-14");
      // flex-1 across a 4-item row divides the bar's width evenly (at 360px, 90px per item).
      expect(target.className).toContain("flex-[1_1_0]");
    }
  });

  // docs/design/pages/Today.dc.html: the tab bar's own look.
  it("each tab draws an icon above its label; the current tab is bold accent text, the others medium muted", () => {
    render(<BottomTabBar locale="en" />);
    const nav = screen.getByRole("navigation", { name: "Primary" });
    for (const target of within(nav).getAllByRole("link")) {
      expect(target.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
      expect(target.className).toContain("flex-col");
      expect(target.className).toContain("text-xs");
    }
    const [today, applications] = within(nav).getAllByRole("link");
    expect(applications?.className).toContain("font-bold");
    expect(applications?.className).toContain("text-accent-text");
    expect(today?.className).toContain("font-medium");
    expect(today?.className).toContain("text-muted");
    expect(today?.className).not.toContain("text-accent-text");
  });

  it("is sticky at the bottom on a surface with a top border, and is phone only", () => {
    render(<BottomTabBar locale="en" />);
    const { className } = screen.getByRole("navigation", { name: "Primary" });
    for (const token of ["sticky", "bottom-0", "bg-surface", "border-t", "min-[641px]:hidden"]) {
      expect(className).toContain(token);
    }
  });

  it.each(["/en/admin", "/en/admin/reports", "/en/settings"])(
    "on %s no tab is current (the Menu tab that was current there is gone)",
    (path) => {
      route.path = path;
      render(<BottomTabBar locale="en" />);
      expect(screen.getAllByRole("link").every((link) => link.getAttribute("aria-current") === null)).toBe(true);
    },
  );
});
