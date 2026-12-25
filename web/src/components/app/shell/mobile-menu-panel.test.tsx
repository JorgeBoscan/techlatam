import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { AppSession } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";

import { MobileMenuPanel } from "./mobile-menu-panel";

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

function renderDrawer(session: AppSession): HTMLElement {
  render(
    <SessionContext.Provider value={{ session, isLoading: false, error: undefined, signOut: vi.fn() }}>
      <MobileMenuPanel locale="en" open onOpenChange={vi.fn()} />
    </SessionContext.Provider>,
  );
  return screen.getByRole("dialog");
}

// v1-27: the drawer's avatar draws the same letter, from the same source, as the bar's avatar: the display hint's
// initial before the session is verified (no email yet), and the profile icon when there is no letter at all.
describe("MobileMenuPanel avatar", () => {
  it("shows the hint's initial while the session is only the display hint", () => {
    const drawer = renderDrawer({ identity: { id: "", email: "", initial: "U" }, role: "user" });
    expect(drawer.querySelector(".tl-avatar-initial")?.textContent).toBe("U");
    expect(drawer.querySelector(".tl-avatar-icon")).toBeNull();
  });

  it("falls back to the email's first letter", () => {
    const drawer = renderDrawer({ identity: { id: "u1", email: "ana@example.test" }, role: "user" });
    expect(within(drawer).getByText("A").className).toContain("tl-avatar-initial");
  });

  it("shows the profile icon when there is no letter", () => {
    const drawer = renderDrawer({ identity: { id: "", email: "" }, role: "user" });
    expect(drawer.querySelector(".tl-avatar-icon svg")).not.toBeNull();
  });
});

// v1-70: Today.dc.html's drawer row: the name in bold (15 px) above the email (13 px, muted); no name, no strong.
describe("MobileMenuPanel identity", () => {
  it("with a name: the name above the email, and two initials", () => {
    const drawer = renderDrawer({
      identity: { id: "u1", email: "ana@example.test", name: "Ana Pérez" },
      role: "user",
    });
    const strong = drawer.querySelector("strong");
    expect(strong?.textContent).toBe("Ana Pérez");
    expect(strong?.nextElementSibling?.textContent).toBe("ana@example.test");
    expect(drawer.querySelector(".tl-avatar-initial")?.textContent).toBe("AP");
  });

  it("without a name: no strong element", () => {
    const drawer = renderDrawer({ identity: { id: "u1", email: "ana@example.test" }, role: "user" });
    expect(drawer.querySelector("strong")).toBeNull();
    expect(within(drawer).getByText("ana@example.test")).toBeDefined();
  });

  it("a hint's initials win until the session resolves", () => {
    const drawer = renderDrawer({ identity: { id: "", email: "", initial: "JB" }, role: "user" });
    expect(drawer.querySelector(".tl-avatar-initial")?.textContent).toBe("JB");
  });
});
