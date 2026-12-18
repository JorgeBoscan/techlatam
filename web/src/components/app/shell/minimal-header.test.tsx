import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { AppSession, SessionContextValue } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";

import { MinimalHeader } from "./minimal-header";

const session: AppSession = { identity: { id: "u1", email: "ana@example.test" }, role: "user" };
const value: SessionContextValue = { session, isLoading: false, error: undefined, signOut: vi.fn() };

function renderHeader(): void {
  render(
    <SessionContext.Provider value={value}>
      <MinimalHeader locale="en" />
    </SessionContext.Provider>,
  );
}

afterEach(() => {
  window.localStorage.clear();
  document.documentElement.classList.remove("light", "dark");
});

// docs/design/pages/Maintenance.dc.html: the logo and the avatar menu only.
describe("MinimalHeader", () => {
  it("has the logo and the avatar menu and nothing else: no nav, language or theme control", () => {
    renderHeader();
    expect(screen.getByRole("link", { name: "techlatam home" })).toBeDefined();
    expect(screen.getAllByRole("button")).toHaveLength(1);
    expect(screen.queryByRole("navigation")).toBeNull();
    expect(screen.queryByLabelText("Language")).toBeNull();
    expect(screen.queryByLabelText("Switch light or dark theme")).toBeNull();
  });

  it("the avatar is a 44 px round button showing the initial and opens the account menu", async () => {
    const user = userEvent.setup();
    renderHeader();
    const avatar = screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ });
    expect(avatar.querySelector(".tl-avatar-initial")?.textContent).toBe("A");
    for (const token of ["h-11", "w-11", "rounded-full", "bg-accent-soft", "text-accent-text", "font-bold"]) {
      expect(avatar.className).toContain(token);
    }
    await user.click(avatar);
    expect(screen.getByRole("menuitem", { name: "Sign out" })).toBeDefined();
  });

  it("pads 12/24 at every width", () => {
    const { container } = render(
      <SessionContext.Provider value={value}>
        <MinimalHeader locale="en" />
      </SessionContext.Provider>,
    );
    const inner = container.querySelector("header > div");
    expect(inner?.className).toContain("px-6");
    expect(inner?.className).toContain("py-3");
    expect(inner?.className).toContain("box-content");
  });

  // After a language switch the new page's <html> has no theme class; the
  // header's ThemeKeeper puts the stored theme back (same bug as the other headers).
  it("puts the stored dark theme back on <html> when it mounts", () => {
    window.localStorage.setItem("tl.theme", "dark");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    renderHeader();
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });
});
