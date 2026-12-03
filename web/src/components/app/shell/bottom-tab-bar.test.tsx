import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { BottomTabBar } from "./bottom-tab-bar";

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/applications",
}));

/**
 * T061: F9's five phone tab-bar items, in order, with the active tab
 * marked both visually and via `aria-current` — and the 44 px minimum
 * target checked by construction (min-h-14 = 56px; see bottom-tab-bar.tsx's
 * comment for the width arithmetic at 360 px, which jsdom cannot measure
 * directly since it does no layout).
 */
describe("BottomTabBar (T061)", () => {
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
      expect(target.className).toContain("flex-1");
    }
  });

  it("the Menu button opens the panel and reflects open state via aria-expanded", () => {
    const onOpenMenu = vi.fn();
    const { rerender } = render(<BottomTabBar locale="en" menuOpen={false} onOpenMenu={onOpenMenu} />);
    const menuButton = screen.getByRole("button", { name: "Menu" });
    expect(menuButton.getAttribute("aria-expanded")).toBe("false");
    menuButton.click();
    expect(onOpenMenu).toHaveBeenCalledTimes(1);

    rerender(<BottomTabBar locale="en" menuOpen onOpenMenu={onOpenMenu} />);
    expect(screen.getByRole("button", { name: "Menu" }).getAttribute("aria-expanded")).toBe("true");
  });
});
