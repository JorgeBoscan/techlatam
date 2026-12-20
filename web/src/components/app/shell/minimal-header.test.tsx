import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";

import { SESSION_HINT_KEY } from "@/lib/auth/session-hint";
import { REFRESH_TOKEN_KEY } from "@/lib/auth/stored-session";

import { MinimalHeader } from "./minimal-header";

const AVATAR = /^J\s*—\s*Account menu$/;

/** What this browser saved at its last sign-in: the refresh token and the display hint (a missing half is left out). */
function seed({ token = true, hint = '{"signedIn":true,"initial":"J","role":"user"}' } = {}): void {
  if (token) window.localStorage.setItem(REFRESH_TOKEN_KEY, "refresh-token");
  if (hint !== "") window.localStorage.setItem(SESSION_HINT_KEY, hint);
}

async function renderHeader(): Promise<void> {
  render(<MinimalHeader locale="en" />);
  // The saved sign-in is read after mount: wait until one of the two variants is gone.
  await waitFor(() => {
    expect(screen.queryByRole("link", { name: "Sign in" }) === null || screen.queryByRole("button") === null).toBe(
      true,
    );
  });
}

afterEach(() => {
  window.localStorage.clear();
  document.documentElement.classList.remove("light", "dark");
});

// docs/design/pages/Maintenance.dc.html: the logo and the avatar menu only; its state is the browser's saved sign-in.
describe("MinimalHeader", () => {
  it("signed out: the logo and one Sign in link, no avatar, no nav, language or theme control", async () => {
    await renderHeader();
    expect(screen.getByRole("link", { name: "techlatam home" })).toBeDefined();
    const signIn = screen.getByRole("link", { name: "Sign in" });
    expect(signIn.getAttribute("href")).toBe("/en/sign-in");
    expect(signIn.className).toContain("min-h-11");
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("navigation")).toBeNull();
    expect(screen.queryByLabelText("Language")).toBeNull();
    expect(screen.queryByLabelText("Switch light or dark theme")).toBeNull();
  });

  it.each([
    ["a hint without a stored session", { token: false }],
    ["a stored session without a hint", { hint: "" }],
    ["a hint that does not parse", { hint: "{not json" }],
    [
      "a hint with an empty initial (theme-init.js sets no initial for it)",
      { hint: '{"signedIn":true,"initial":"","role":"user"}' },
    ],
    ["a hint with the wrong shape", { hint: '{"signedIn":true,"initial":"JJ","role":"root"}' }],
  ])("%s is signed out", async (_name, saved) => {
    seed(saved);
    await renderHeader();
    expect(screen.getByRole("link", { name: "Sign in" })).toBeDefined();
    expect(screen.queryByRole("button", { name: /Account menu/ })).toBeNull();
  });

  it("signed in: the avatar shows the hint's letter, opens the menu, and there is no Sign in link", async () => {
    const user = userEvent.setup();
    seed();
    await renderHeader();
    const avatar = screen.getByRole("button", { name: AVATAR });
    expect(avatar.querySelector(".tl-avatar-initial")?.textContent).toBe("J");
    for (const token of ["h-11", "w-11", "rounded-full", "bg-accent-soft", "text-accent-text", "font-bold"]) {
      expect(avatar.className).toContain(token);
    }
    expect(screen.queryByRole("link", { name: "Sign in" })).toBeNull();
    await user.click(avatar);
    const menu = screen.getByRole("menu", { name: "Account" });
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent),
    ).toEqual(["Settings", "Privacy center", "Sign out"]);
    expect(menu.firstElementChild?.getAttribute("role")).toBe("menuitem");
    expect(within(menu).queryByText(/FAQ|@/)).toBeNull();
    expect(within(menu).getByRole("menuitem", { name: "Settings" }).getAttribute("href")).toBe("/en/settings");
    expect(within(menu).getByRole("menuitem", { name: "Privacy center" }).getAttribute("href")).toBe(
      "/en/privacy-center",
    );
  });

  it("an admin's menu adds Admin (admins only) after Privacy center", async () => {
    const user = userEvent.setup();
    seed({ hint: '{"signedIn":true,"initial":"J","role":"admin"}' });
    await renderHeader();
    await user.click(screen.getByRole("button", { name: AVATAR }));
    const items = within(screen.getByRole("menu", { name: "Account" })).getAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual([
      "Settings",
      "Privacy center",
      "Admin (admins only)",
      "Sign out",
    ]);
  });

  it("pads 12/24 at every width", async () => {
    await renderHeader();
    const inner = document.querySelector("header > div");
    expect(inner?.className).toContain("px-6");
    expect(inner?.className).toContain("py-3");
    expect(inner?.className).toContain("box-content");
  });

  // After a language switch the new page's <html> has no theme class; the
  // header's ThemeKeeper puts the stored theme back (same bug as the other headers).
  it("puts the stored dark theme back on <html> when it mounts", async () => {
    window.localStorage.setItem("tl.theme", "dark");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    await renderHeader();
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  // FR-005: the shared sign-out clears the stored session and the display hint, then leaves the page.
  it("Sign out clears the stored session and the hint and leaves the page", async () => {
    const user = userEvent.setup();
    const originalLocation = window.location;
    let href = "";
    Object.defineProperty(window, "location", {
      configurable: true,
      value: {
        set href(value: string) {
          href = value;
        },
      },
    });
    try {
      seed();
      await renderHeader();
      await user.click(screen.getByRole("button", { name: AVATAR }));
      await user.click(screen.getByRole("menuitem", { name: "Sign out" }));
      await waitFor(() => {
        expect(href).not.toBe("");
      });
      expect(window.localStorage.getItem(SESSION_HINT_KEY)).toBeNull();
      expect(window.localStorage.getItem(REFRESH_TOKEN_KEY)).toBeNull();
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: originalLocation });
    }
  });
});
