import { render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { BottomTabBar } from "./bottom-tab-bar";

const route = vi.hoisted(() => ({ path: "/en/applications" }));

vi.mock("next/navigation", () => ({
  usePathname: () => route.path,
}));

/**
 * T061: F9's five phone tab-bar items, in order, with the active tab
 * marked both visually and via `aria-current` — and the 44 px minimum
 * target checked by construction (min-h-14 = 56px; see bottom-tab-bar.tsx's
 * comment for the width arithmetic at 360 px, which jsdom cannot measure
 * directly since it does no layout).
 */
describe("BottomTabBar (T061)", () => {
  afterEach(() => {
    route.path = "/en/applications";
  });

  it("renders F9's five items in order", () => {
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    const nav = screen.getByRole("navigation", { name: "Primary" });
    const links = within(nav)
      .getAllByRole("link")
      .map((el) => el.textContent);
    const button = within(nav).getByRole("button").textContent;
    // Short labels (review cycle 1, item 5): F9 names a shorter set for
    // the tab bar than the header ("My applications"/"Connect your AI")
    // — see nav-items.ts's tabBarItems comment.
    expect([...links, button]).toStrictEqual(["Today", "Applications", "Profile", "Connect AI", "Menu"]);
  });

  it('the Menu tab is named "Menu — Open menu" (the name starts with the visible label) and shows the label Menu', () => {
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    const button = screen.getByRole("button", { name: "Menu — Open menu" });
    expect(button.getAttribute("aria-label")).toBe("Menu — Open menu");
    expect(button.textContent).toBe("Menu");
  });

  it("marks the active tab with aria-current, matching the current path", () => {
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    const active = screen.getByRole("link", { name: "Applications" });
    expect(active.getAttribute("aria-current")).toBe("page");
    const inactive = screen.getByRole("link", { name: "Today" });
    expect(inactive.getAttribute("aria-current")).toBeNull();
  });

  it("every tab's touch target is at least 44px tall by construction (min-h-14 = 56px)", () => {
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    const nav = screen.getByRole("navigation", { name: "Primary" });
    const targets = [...within(nav).getAllByRole("link"), within(nav).getByRole("button")];
    for (const target of targets) {
      expect(target.className).toContain("min-h-14");
      // flex-1 across a 5-item row divides the bar's width evenly (at
      // 360px that's ~72px per item, over the 44px minimum — T061's
      // "check the maths" edge case).
      expect(target.className).toContain("flex-[1_1_0]");
    }
  });

  it("the Menu button opens the panel and reflects open state via aria-expanded", () => {
    const onOpenMenu = vi.fn();
    const { rerender } = render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={onOpenMenu} />);
    const menuButton = screen.getByRole("button", { name: "Menu — Open menu" });
    expect(menuButton.getAttribute("aria-expanded")).toBe("false");
    menuButton.click();
    expect(onOpenMenu).toHaveBeenCalledTimes(1);

    rerender(<BottomTabBar locale="en" menuOpen onOpenMenu={onOpenMenu} />);
    expect(screen.getByRole("button", { name: "Menu — Open menu" }).getAttribute("aria-expanded")).toBe("true");
  });

  // docs/design/pages/Today.dc.html: the tab bar's own look.
  it("each tab draws an icon above its label; the current tab is bold accent text, the others medium muted", () => {
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    const nav = screen.getByRole("navigation", { name: "Primary" });
    const targets = [...within(nav).getAllByRole("link"), within(nav).getByRole("button")];
    for (const target of targets) {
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
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    const { className } = screen.getByRole("navigation", { name: "Primary" });
    for (const token of ["sticky", "bottom-0", "bg-surface", "border-t", "min-[641px]:hidden"]) {
      expect(className).toContain(token);
    }
  });

  it("the Menu tab announces a dialog", () => {
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    expect(screen.getByRole("button", { name: "Menu — Open menu" }).getAttribute("aria-haspopup")).toBe("dialog");
  });

  it.each(["/en/admin", "/en/admin/reports", "/en/settings"])(
    "on a page the drawer leads to (%s), Menu is the current tab, as the Admin*, Settings and Privacy renders draw it",
    (path) => {
      route.path = path;
      render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
      const menu = screen.getByRole("button", { name: "Menu — Open menu" });
      expect(menu.getAttribute("aria-current")).toBe("page");
      expect(menu.className.split(" ")).toEqual(expect.arrayContaining(["font-bold", "text-accent-text"]));
      expect(screen.getAllByRole("link").every((link) => link.getAttribute("aria-current") === null)).toBe(true);
    },
  );

  it("elsewhere Menu is not the current tab", () => {
    render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={vi.fn()} />);
    const menu = screen.getByRole("button", { name: "Menu — Open menu" });
    expect(menu.getAttribute("aria-current")).toBeNull();
    expect(menu.className.split(" ")).toContain("font-medium");
  });
});
