import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { AppSession } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";

import { AccountMenu, initialOf } from "./account-menu";
import { maintenanceMenuLinks } from "./nav-items";

const signOut = vi.fn();
const session: AppSession = { identity: { id: "u1", email: "ana@example.test" }, role: "user" };

function renderMenu(): void {
  render(
    <SessionContext.Provider value={{ session, isLoading: false, error: undefined, signOut }}>
      <AccountMenu locale="en" />
    </SessionContext.Provider>,
  );
}

describe("initialOf", () => {
  it("is the first letter of the email, upper case; empty when there is no session", () => {
    expect(initialOf("ana@example.test")).toBe("A");
    expect(initialOf(undefined)).toBe("");
  });
});

// docs/design/pages/Today.dc.html: `aria-haspopup="menu"` avatar and a 260 px
// `role="menu"` with who is signed in, Settings, Privacy center, FAQ, Sign out.
describe("AccountMenu", () => {
  it("the avatar announces a menu; the menu is 260 px wide with the menu shadow", async () => {
    const user = userEvent.setup();
    renderMenu();
    const avatar = screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ });
    expect(avatar.getAttribute("aria-haspopup")).toBe("menu");
    expect(avatar.getAttribute("aria-expanded")).toBe("false");
    // The name comes from content (FR-001), so it is whole before hydration: no aria-label, a hidden separator + purpose.
    expect(avatar.hasAttribute("aria-label")).toBe(false);
    expect(avatar.querySelector(".sr-only .tl-avatar-sep")?.textContent).toBe(" — ");
    await user.click(avatar);
    expect(avatar.getAttribute("aria-expanded")).toBe("true");
    const menu = screen.getByRole("menu", { name: "Account" });
    for (const token of ["w-[260px]", "rounded-[14px]", "shadow-menu"]) {
      expect(menu.className).toContain(token);
    }
  });

  it("lists the email, then the links in the design's order, then Sign out in danger", async () => {
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ }));
    const menu = screen.getByRole("menu", { name: "Account" });
    expect(within(menu).getByText("ana@example.test")).toBeDefined();
    const items = within(menu).getAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual(["Settings", "Privacy center", "FAQ", "Sign out"]);
    for (const item of items) {
      expect(item.className).toContain("min-h-11");
    }
    expect(items[3]?.className).toContain("text-danger");
    expect(within(menu).getAllByRole("separator")).toHaveLength(2);
  });

  it("Sign out calls the session's signOut", async () => {
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ }));
    await user.click(screen.getByRole("menuitem", { name: "Sign out" }));
    expect(signOut).toHaveBeenCalledTimes(1);
  });

  it("Escape closes it and returns focus to the avatar", async () => {
    const user = userEvent.setup();
    renderMenu();
    const avatar = screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ });
    await user.click(avatar);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(avatar);
  });

  // The maintenance page's menu (v1-44): no identity block, no FAQ, no gap above the first row.
  it("with identity off and the maintenance links: no email, no separator above the first row, no FAQ", async () => {
    const user = userEvent.setup();
    render(
      <SessionContext.Provider value={{ session, isLoading: false, error: undefined, signOut }}>
        <AccountMenu locale="en" links={maintenanceMenuLinks} identity={false} />
      </SessionContext.Provider>,
    );
    await user.click(screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ }));
    const menu = screen.getByRole("menu", { name: "Account" });
    expect(menu.firstElementChild?.getAttribute("role")).toBe("menuitem");
    expect(within(menu).queryByText("ana@example.test")).toBeNull();
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent),
    ).toEqual(["Settings", "Privacy center", "Sign out"]);
    expect(within(menu).getAllByRole("separator")).toHaveLength(1);
  });
});
