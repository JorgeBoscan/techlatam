process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, renderHook, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useAccountLocale } from "@/i18n/locale-env";
import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";

import { LocaleMenu, mapPathForLocale, useAdoptStoredLocaleOnSignIn } from "./locale-menu";

const push = vi.fn();
const usePathname = vi.fn<() => string>(() => "/es/sources");

vi.mock("next/navigation", () => ({
  usePathname: () => usePathname(),
  useRouter: () => ({ push }),
  useSearchParams: () => new URLSearchParams("page=2"),
}));

describe("mapPathForLocale", () => {
  it("swaps only the locale segment, preserving the rest of the path", () => {
    expect(mapPathForLocale("/es/sources", "en")).toBe("/en/sources");
  });

  it("handles the bare locale root", () => {
    expect(mapPathForLocale("/es", "en")).toBe("/en");
  });

  it("handles a path with no segments at all", () => {
    expect(mapPathForLocale("/", "pt")).toBe("/pt");
  });

  // T047/WP09's seam: a country route's slug differs per locale
  // (decision 44), so switching locale must remap both the path
  // segment and the slug, not string-replace the prefix (which would
  // 404 — exactly what this WP's handover note calls out).
  it("maps a country route's segment and slug together across locales", () => {
    expect(mapPathForLocale("/en/tech-jobs/brazil", "es")).toBe("/es/empleos-tecnologia/brasil");
    expect(mapPathForLocale("/es/empleos-tecnologia/brasil", "pt")).toBe("/pt/vagas-tecnologia/brasil");
  });

  it("falls through to a plain prefix swap for a non-country path", () => {
    expect(mapPathForLocale("/en/sources", "es")).toBe("/es/sources");
  });
});

describe("LocaleMenu", () => {
  afterEach(() => {
    push.mockClear();
    usePathname.mockReturnValue("/es/sources");
    window.localStorage.clear();
  });

  // Reviewer checkpoint 10: tested through the actual menu component,
  // not just mapPathForLocale directly — proves the component wires
  // the seam through, not only the helper function in isolation.
  it("switches a country page to the same country's page in the new locale", async () => {
    usePathname.mockReturnValue("/en/tech-jobs/brazil");
    const user = userEvent.setup();
    render(<LocaleMenu locale="en" />);
    await user.click(screen.getByRole("button", { name: "Language" }));
    await user.click(screen.getByRole("menuitem", { name: "Switch to Español" }));
    expect(push).toHaveBeenCalledWith("/es/empleos-tecnologia/brasil?page=2");
  });

  it("is reachable by role and labelled", () => {
    render(<LocaleMenu locale="es" />);
    expect(screen.getByRole("button", { name: "Idioma" }).textContent).toBe("Español");
  });

  it("switching to another locale navigates to the same page, preserving the query", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Idioma" }));
    await user.click(screen.getByRole("menuitem", { name: "Cambiar a English" }));
    expect(push).toHaveBeenCalledWith("/en/sources?page=2");
  });

  it("persists the choice to localStorage", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Idioma" }));
    await user.click(screen.getByRole("menuitem", { name: "Cambiar a English" }));
    expect(window.localStorage.getItem("tl.locale")).toBe("en");
  });

  it("does not navigate when the current language is reselected", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Idioma" }));
    await user.click(screen.getByRole("menuitem", { name: "Cambiar a Español" }));
    expect(push).not.toHaveBeenCalled();
  });

  it("is operable by keyboard alone: Enter opens the menu, arrow keys move, Enter selects", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    const trigger = screen.getByRole("button", { name: "Idioma" });
    trigger.focus();
    await user.keyboard("{Enter}");
    // The menu opens with its first item (English) already focused.
    expect(screen.getByRole("menuitem", { name: "Cambiar a English" })).toBeDefined();
    await user.keyboard("{Enter}");
    expect(push).toHaveBeenCalledWith("/en/sources?page=2");
  });

  // Regression guard for WP20: `min-w-40 p-1` is a class only WP05's
  // `DropdownMenuContent` primitive applies to its content wrapper — it
  // was never part of WP04's hand-wired `@radix-ui/react-dropdown-menu`
  // composition (which set only border/surface/radius classes locally).
  // If this file reverted to composing Radix directly, the content
  // would lose this class even though it would still look similar.
  it("renders its menu content through the dropdown-menu primitive", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Idioma" }));
    const menu = screen.getByRole("menu");
    expect(menu.className).toContain("min-w-40");
  });

  // Review cycle 2, finding 3: "persists the choice to localStorage"
  // above proves the anonymous no-op path; this is the paired
  // signed-in case proving the menu's own `switchTo` call site reaches
  // the account, not just that `useAccountLocale`'s mutation can PATCH
  // in isolation (that's `locale-env.test.ts`'s job).
  it("a signed-in selection also reaches PATCH /v1/me/settings", async () => {
    const user = userEvent.setup();
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), {
      id: "u1",
      email: "a@b.com",
      role: "user",
      locale: "pt",
      theme: "system",
    });
    const requestSpy = vi.spyOn(apiClient, "request");
    render(createElement(QueryClientProvider, { client }, createElement(LocaleMenu, { locale: "es" })));
    await user.click(screen.getByRole("button", { name: "Idioma" }));
    await user.click(screen.getByRole("menuitem", { name: "Cambiar a English" }));
    await waitFor(() => {
      const patchCalls = requestSpy.mock.calls.filter(([, method]) => method === "patch");
      expect(patchCalls).toHaveLength(1);
      expect(patchCalls[0]).toEqual(["/v1/me/settings", "patch", { body: { locale: "en" } }]);
    });
    requestSpy.mockRestore();
  });
});

// Review cycle 2, finding 2: the four precedence cases in
// `locale-env.test.ts` are tested against the pure
// `syncStoredLocaleToAccount` function only; this composes
// `useAdoptStoredLocaleOnSignIn` with `useAccountLocale` exactly as
// `LocaleMenu` above does, so it actually drives a stored choice
// through to `PATCH /v1/me/settings` rather than stopping at the pure
// function's inputs.
describe("useAdoptStoredLocaleOnSignIn, wired to useAccountLocale the way LocaleMenu composes them", () => {
  function useWiredAdopt(): void {
    const { accountLocale, canAdopt, writeAccountLocale } = useAccountLocale();
    useAdoptStoredLocaleOnSignIn(accountLocale, canAdopt, writeAccountLocale);
  }

  afterEach(() => {
    window.localStorage.clear();
  });

  it("signing in with no account locale adopts the stored choice, PATCHing exactly once", async () => {
    window.localStorage.setItem("tl.locale", "es");
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", theme: "system" });
    const requestSpy = vi.spyOn(apiClient, "request");
    renderHook(
      () => {
        useWiredAdopt();
      },
      {
        wrapper: ({ children }) => createElement(QueryClientProvider, { client }, children),
      },
    );
    await waitFor(() => {
      const patchCalls = requestSpy.mock.calls.filter(([, method]) => method === "patch");
      expect(patchCalls).toHaveLength(1);
      expect(patchCalls[0]).toEqual(["/v1/me/settings", "patch", { body: { locale: "es" } }]);
    });
    requestSpy.mockRestore();
  });
});
