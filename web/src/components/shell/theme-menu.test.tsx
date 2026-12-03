process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, renderHook, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { type ThemePreference, useAccountTheme } from "@/i18n/theme";
import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";

import { ThemeMenu, useAccountThemeSync } from "./theme-menu";

describe("ThemeMenu", () => {
  afterEach(() => {
    window.localStorage.clear();
    document.documentElement.classList.remove("light", "dark");
  });

  it("is reachable by role and labelled, showing the active option", () => {
    const onChange = vi.fn();
    render(<ThemeMenu locale="en" current="system" onChange={onChange} />);
    const trigger = screen.getByRole("button", { name: "Theme" });
    expect(trigger.textContent).toBe("System");
  });

  it("offers System, Light and Dark", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<ThemeMenu locale="en" current="system" onChange={onChange} />);
    await user.click(screen.getByRole("button", { name: "Theme" }));
    expect(screen.getByRole("menuitem", { name: "System" })).toBeDefined();
    expect(screen.getByRole("menuitem", { name: "Light" })).toBeDefined();
    expect(screen.getByRole("menuitem", { name: "Dark" })).toBeDefined();
  });

  it("announces the active option via aria-current", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<ThemeMenu locale="en" current="dark" onChange={onChange} />);
    await user.click(screen.getByRole("button", { name: "Theme" }));
    expect(screen.getByRole("menuitem", { name: "Dark" }).getAttribute("aria-current")).toBe("true");
    expect(screen.getByRole("menuitem", { name: "Light" }).getAttribute("aria-current")).toBe("false");
  });

  it("selecting Dark persists the choice, applies the class and notifies the caller", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<ThemeMenu locale="en" current="system" onChange={onChange} />);
    await user.click(screen.getByRole("button", { name: "Theme" }));
    await user.click(screen.getByRole("menuitem", { name: "Dark" }));
    expect(window.localStorage.getItem("tl.theme")).toBe("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(onChange).toHaveBeenCalledWith("dark");
  });

  it("is operable by keyboard alone: Enter opens the menu, arrow keys move, Enter selects", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<ThemeMenu locale="en" current="light" onChange={onChange} />);
    const trigger = screen.getByRole("button", { name: "Theme" });
    trigger.focus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("menuitem", { name: "Dark" })).toBeDefined();
    await user.keyboard("{ArrowDown}{ArrowDown}{Enter}");
    expect(onChange).toHaveBeenCalledWith("dark");
  });

  // Regression guard for WP20: `min-w-40 p-1` is a class only WP05's
  // `DropdownMenuContent` primitive applies to its content wrapper — it
  // was never part of WP04's hand-wired `@radix-ui/react-dropdown-menu`
  // composition (which set only border/surface/radius classes locally).
  // If this file reverted to composing Radix directly, the content
  // would lose this class even though it would still look similar.
  it("renders its menu content through the dropdown-menu primitive", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<ThemeMenu locale="en" current="system" onChange={onChange} />);
    await user.click(screen.getByRole("button", { name: "Theme" }));
    const menu = screen.getByRole("menu");
    expect(menu.className).toContain("min-w-40");
  });

  // Review cycle 2, finding 3: the anonymous case above proves storage
  // alone is written; this is the paired signed-in case proving the
  // menu's own `select` call site actually reaches the account, not
  // just that `useAccountTheme`'s mutation can PATCH in isolation
  // (that's `theme.test.ts`'s job).
  it("a signed-in selection also reaches PATCH /v1/me/settings", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), {
      id: "u1",
      email: "a@b.com",
      role: "user",
      locale: "en",
      theme: "light",
    });
    const requestSpy = vi.spyOn(apiClient, "request");
    render(
      createElement(
        QueryClientProvider,
        { client },
        createElement(ThemeMenu, { locale: "en", current: "light", onChange }),
      ),
    );
    await user.click(screen.getByRole("button", { name: "Theme" }));
    await user.click(screen.getByRole("menuitem", { name: "Dark" }));
    await waitFor(() => {
      const patchCalls = requestSpy.mock.calls.filter(([, method]) => method === "patch");
      expect(patchCalls).toHaveLength(1);
      expect(patchCalls[0]).toEqual(["/v1/me/settings", "patch", { body: { theme: "dark" } }]);
    });
    requestSpy.mockRestore();
  });
});

// Review cycle 2, finding 1: `theme.test.ts`'s "mechanism" test only
// asserts `useAccountTheme`'s two output fields; it still passes
// against a `useAccountThemeSync` that does nothing. This composes the
// two hooks
// exactly as `ThemeMenu` above does, so it actually drives the
// correction through to `applyAndStore` rather than stopping at the
// inputs.
describe("useAccountThemeSync, wired to useAccountTheme the way ThemeMenu composes them", () => {
  function useWiredThemeSync(current: ThemePreference, applyAndStore: (preference: ThemePreference) => void): void {
    const { accountTheme, canAdopt, writeAccountTheme } = useAccountTheme();
    useAccountThemeSync({ accountTheme, canAdopt, current, applyAndStore, writeToAccount: writeAccountTheme });
  }

  it("corrects the visible theme to the account's differing value", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), {
      id: "u1",
      email: "a@b.com",
      role: "user",
      locale: "en",
      theme: "dark",
    });
    const applyAndStore = vi.fn();
    renderHook(
      () => {
        useWiredThemeSync("light", applyAndStore);
      },
      {
        wrapper: ({ children }) => createElement(QueryClientProvider, { client }, children),
      },
    );
    await waitFor(() => {
      expect(applyAndStore).toHaveBeenCalledWith("dark");
    });
  });
});
