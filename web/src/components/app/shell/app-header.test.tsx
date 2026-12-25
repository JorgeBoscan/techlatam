process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { AppSession } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";

import { AppHeader } from "./app-header";
import { MobileMenuPanel } from "./mobile-menu-panel";

const push = vi.fn();
const signOut = vi.fn();
vi.mock("next/navigation", () => ({
  usePathname: () => "/en/applications",
  useRouter: () => ({ push }),
  useSearchParams: () => new URLSearchParams(),
}));

const session: AppSession = { identity: { id: "u1", email: "ana@example.test" }, role: "user" };

function Providers({ children }: { readonly children: React.ReactNode }): React.ReactElement {
  return (
    <QueryClientProvider client={new QueryClient()}>
      <SessionContext.Provider value={{ session, isLoading: false, error: undefined, signOut }}>
        {children}
      </SessionContext.Provider>
    </QueryClientProvider>
  );
}

// docs/design/pages/Today.dc.html: the signed-in header.
describe("AppHeader", () => {
  function renderHeader(onToggleMenu = vi.fn()): void {
    render(
      <Providers>
        <AppHeader locale="en" menuOpen={false} onToggleMenu={onToggleMenu} />
      </Providers>,
    );
  }

  // Today.dc.html: the wordmark links to the landing page (Main.dc.html), not to Today.
  it("the logo links to the landing page", () => {
    renderHeader();
    expect(screen.getByRole("link", { name: "techlatam home" }).getAttribute("href")).toBe("/en");
  });

  it("the current nav item is 600 ink with an accent underline and aria-current; the others 500 muted", () => {
    renderHeader();
    const nav = screen.getByRole("navigation", { name: "Main" });
    const current = within(nav).getByRole("link", { name: "My applications" });
    expect(current.getAttribute("aria-current")).toBe("page");
    expect(current.firstElementChild?.className).toContain("border-accent");
    expect(current.firstElementChild?.className).toContain("font-semibold");
    expect(current.firstElementChild?.className).toContain("text-text");
    const other = within(nav).getByRole("link", { name: "Today" });
    expect(other.getAttribute("aria-current")).toBeNull();
    expect(other.firstElementChild?.className).toContain("border-transparent");
    expect(other.firstElementChild?.className).toContain("font-medium");
    expect(other.firstElementChild?.className).toContain("text-muted");
  });

  it("each nav link is a 44 px target", () => {
    renderHeader();
    for (const link of within(screen.getByRole("navigation", { name: "Main" })).getAllByRole("link")) {
      expect(link.className).toContain("min-h-11");
    }
  });

  it("has the language button, the theme toggle and the avatar on the right, and a menu button for the phone bar", () => {
    renderHeader();
    expect(screen.getByRole("button", { name: "English — Language" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Switch light or dark theme" })).toBeDefined();
    expect(screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ })).toBeDefined();
    const menu = screen.getByRole("button", { name: "Open menu" });
    expect(menu.getAttribute("aria-haspopup")).toBe("dialog");
    expect(menu.className).toContain("min-[641px]:hidden");
    expect(menu.className).toContain("tl-needs-js");
    expect(screen.getByRole("navigation", { name: "Main" }).className).toContain("min-[641px]:flex");
  });

  it("hides the language wrapper with scripts off, like the menu button", () => {
    renderHeader();
    const wrapper = screen
      .getByRole("button", { name: "English — Language" })
      .closest('div[class*="min-[641px]:block"]');
    expect(wrapper?.className).toContain("tl-needs-js");
  });

  it("the menu button asks the shell to open the drawer", async () => {
    const onToggleMenu = vi.fn();
    renderHeader(onToggleMenu);
    await userEvent.setup().click(screen.getByRole("button", { name: "Open menu" }));
    expect(onToggleMenu).toHaveBeenCalledTimes(1);
  });

  it("pads 12/24 in a content-box 1200 px area, 12/16 on a phone", () => {
    const { container } = render(
      <Providers>
        <AppHeader locale="en" menuOpen={false} onToggleMenu={vi.fn()} />
      </Providers>,
    );
    const inner = container.querySelector("header > div");
    for (const token of ["box-content", "max-w-[1200px]", "px-4", "py-3", "min-[641px]:px-6"]) {
      expect(inner?.className).toContain(token);
    }
  });
});

// v1-27: on a public page the header is in the markup for everyone and CSS shows it from the first paint, with the
// avatar's letter drawn from `--tl-initial` while the avatar is empty (globals.css, `.tl-avatar-initial:empty`).
describe("AppHeader on a public page", () => {
  it("adds its className to the <header> and keeps the avatar's letter in an element CSS can draw into", () => {
    render(
      <SessionContext.Provider value={{ session: undefined, isLoading: true, error: undefined, signOut }}>
        <AppHeader locale="en" menuOpen={false} onToggleMenu={vi.fn()} className="tl-when-in" />
      </SessionContext.Provider>,
    );
    expect(screen.getByRole("banner").classList.contains("tl-when-in")).toBe(true);
    const slot = screen.getByRole("button", { name: "Account menu" }).querySelector(".tl-avatar-initial");
    expect(slot?.textContent).toBe(""); // empty: no text node, so :empty::before draws the hint's initial
    // The neutral avatar: the profile icon in the same circle, until there is an initial (CSS hides it on a hint).
    expect(screen.getByRole("button", { name: "Account menu" }).querySelectorAll(".tl-avatar-icon svg")).toHaveLength(
      1,
    );
  });

  it("with an initial, the slot holds it as text", () => {
    render(
      <SessionContext.Provider
        value={{
          session: { identity: { id: "", email: "", initial: "Z" }, role: "user" },
          isLoading: false,
          error: undefined,
          signOut,
        }}
      >
        <AppHeader locale="en" menuOpen={false} onToggleMenu={vi.fn()} />
      </SessionContext.Provider>,
    );
    expect(
      screen.getByRole("button", { name: /^Z\s*—\s*Account menu$/ }).querySelector(".tl-avatar-initial")?.textContent,
    ).toBe("Z");
  });
});

describe("MobileMenuPanel (the signed-in drawer)", () => {
  function renderPanel(onOpenChange = vi.fn()): void {
    render(
      <Providers>
        <MobileMenuPanel locale="en" open onOpenChange={onOpenChange} />
      </Providers>,
    );
  }

  it("is a modal dialog with the logo, close, who is signed in, the links, Sign out, language and theme", () => {
    renderPanel();
    const dialog = screen.getByRole("dialog", { name: "Menu" });
    expect(dialog.getAttribute("aria-modal")).toBe("true");
    expect(within(dialog).getByRole("link", { name: "techlatam home" }).getAttribute("href")).toBe("/en");
    expect(within(dialog).getByRole("button", { name: "Close menu" })).toBeDefined();
    expect(within(dialog).getByText("ana@example.test")).toBeDefined();
    const nav = within(dialog).getByRole("navigation", { name: "Menu" });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((link) => link.textContent),
    ).toEqual(["Settings", "Privacy center", "Add a job", "FAQ"]);
    expect(within(nav).getByRole("button", { name: "Sign out" }).className).toContain("text-danger");
    expect(within(dialog).getByRole("combobox", { name: "Language" })).toBeDefined();
    expect(within(dialog).getByRole("button", { name: "Switch light or dark theme" })).toBeDefined();
  });

  it("Sign out closes the drawer and signs out", async () => {
    const onOpenChange = vi.fn();
    renderPanel(onOpenChange);
    await userEvent.setup().click(screen.getByRole("button", { name: "Sign out" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(signOut).toHaveBeenCalled();
  });

  it("Escape asks to close it", async () => {
    const onOpenChange = vi.fn();
    renderPanel(onOpenChange);
    await userEvent.setup().keyboard("{Escape}");
    await waitFor(() => {
      expect(onOpenChange).toHaveBeenCalledWith(false);
    });
  });
});
