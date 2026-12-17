process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, renderHook, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { type ThemePreference, useAccountTheme } from "@/i18n/theme";
import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";

import { ThemeKeeper, ThemeToggle, useAccountThemeSync } from "./theme-toggle";

function systemPrefersDark(dark: boolean): void {
  vi.stubGlobal(
    "matchMedia",
    vi.fn((query: string) => ({ matches: dark && query.includes("dark"), media: query })),
  );
}

afterEach(() => {
  window.localStorage.clear();
  document.documentElement.classList.remove("light", "dark");
  vi.unstubAllGlobals();
});

describe("ThemeToggle", () => {
  it("is one labelled 44 px bordered icon button, not a menu", () => {
    systemPrefersDark(false);
    render(<ThemeToggle locale="en" />);
    const button = screen.getByRole("button", { name: "Switch light or dark theme" });
    expect(button.getAttribute("aria-haspopup")).toBeNull();
    expect(button.textContent).toBe("");
    expect(button.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
    for (const token of ["h-11", "w-11", "rounded-[10px]", "border", "bg-surface"]) {
      expect(button.className).toContain(token);
    }
  });

  it("is hidden without JavaScript and takes no space (tl-needs-js, tl-needs-js-collapse)", () => {
    systemPrefersDark(false);
    render(<ThemeToggle locale="en" />);
    expect(screen.getByRole("button", { name: "Switch light or dark theme" }).className).toContain(
      "tl-needs-js-collapse",
    );
  });

  it("starts from a light system: the first click goes dark, the second back to light", async () => {
    systemPrefersDark(false);
    const user = userEvent.setup();
    render(<ThemeToggle locale="en" />);
    const button = screen.getByRole("button", { name: "Switch light or dark theme" });
    await user.click(button);
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(window.localStorage.getItem("tl.theme")).toBe("dark");
    await user.click(button);
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    expect(document.documentElement.classList.contains("light")).toBe(true);
    expect(window.localStorage.getItem("tl.theme")).toBe("light");
  });

  it("starts from a dark system: the first click goes light", async () => {
    systemPrefersDark(true);
    const user = userEvent.setup();
    render(<ThemeToggle locale="en" />);
    await user.click(screen.getByRole("button", { name: "Switch light or dark theme" }));
    expect(document.documentElement.classList.contains("light")).toBe(true);
    expect(window.localStorage.getItem("tl.theme")).toBe("light");
  });

  it("an explicit choice wins over the system setting", async () => {
    systemPrefersDark(true);
    document.documentElement.classList.add("light");
    const user = userEvent.setup();
    render(<ThemeToggle locale="en" />);
    await user.click(screen.getByRole("button", { name: "Switch light or dark theme" }));
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("is a native button: Enter toggles it", async () => {
    systemPrefersDark(false);
    const user = userEvent.setup();
    render(<ThemeToggle locale="en" />);
    screen.getByRole("button", { name: "Switch light or dark theme" }).focus();
    await user.keyboard("{Enter}");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("a signed-in click also reaches PATCH /v1/me/settings", async () => {
    systemPrefersDark(false);
    const user = userEvent.setup();
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", locale: "en", theme: "light" });
    const requestSpy = vi.spyOn(apiClient, "request");
    render(createElement(QueryClientProvider, { client }, createElement(ThemeToggle, { locale: "en" })));
    await user.click(screen.getByRole("button", { name: "Switch light or dark theme" }));
    await waitFor(() => {
      const patchCalls = requestSpy.mock.calls.filter(([, method]) => method === "patch");
      expect(patchCalls).toHaveLength(1);
      expect(patchCalls[0]).toEqual(["/v1/me/settings", "patch", { body: { theme: "dark" } }]);
    });
    requestSpy.mockRestore();
  });
});

// The bug v0-10's reviewer found: after switching language the new page's
// `<html>` has no theme class, so the page renders light while the stored
// theme is dark. Each header mounts a ThemeKeeper that puts it back.
describe("ThemeKeeper", () => {
  it("puts the stored dark theme back on <html> when the header mounts", () => {
    window.localStorage.setItem("tl.theme", "dark");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    render(<ThemeKeeper />);
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("puts the data-js mark back on <html>, which the language button needs to be shown", () => {
    document.documentElement.removeAttribute("data-js");
    render(<ThemeKeeper />);
    expect(document.documentElement.hasAttribute("data-js")).toBe(true);
  });

  it("puts a stored light theme back too", () => {
    window.localStorage.setItem("tl.theme", "light");
    render(<ThemeKeeper />);
    expect(document.documentElement.classList.contains("light")).toBe(true);
  });

  it("leaves the page to the system setting when nothing is stored", () => {
    render(<ThemeKeeper />);
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    expect(document.documentElement.classList.contains("light")).toBe(false);
  });
});

// Composes the two hooks exactly as ThemeKeeper does, so the account's value
// really reaches `applyAndStore`.
describe("useAccountThemeSync, wired to useAccountTheme the way ThemeKeeper composes them", () => {
  function useWiredThemeSync(current: ThemePreference, applyAndStore: (preference: ThemePreference) => void): void {
    const { accountTheme, canAdopt, writeAccountTheme } = useAccountTheme();
    useAccountThemeSync({ accountTheme, canAdopt, current, applyAndStore, writeToAccount: writeAccountTheme });
  }

  it("corrects the visible theme to the account's differing value", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", locale: "en", theme: "dark" });
    const applyAndStore = vi.fn();
    renderHook(
      () => {
        useWiredThemeSync("light", applyAndStore);
      },
      { wrapper: ({ children }) => createElement(QueryClientProvider, { client }, children) },
    );
    await waitFor(() => {
      expect(applyAndStore).toHaveBeenCalledWith("dark");
    });
  });
});
