process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, renderHook, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAccountLocale } from "@/i18n/locale-env";
import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";

import { LocaleMenu, mapPathForLocale, useAdoptStoredLocaleOnSignIn } from "./locale-menu";

const push = vi.fn();
const usePathname = vi.fn<() => string>(() => "/es/sources");

vi.mock("next/navigation", () => ({
  usePathname: () => usePathname(),
  useRouter: () => ({ push }),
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

  it("maps a country by job type route to the same country and job type in the other locale (FR-010)", () => {
    expect(mapPathForLocale("/en/tech-jobs/brazil/design", "es")).toBe("/es/empleos-tecnologia/brasil/diseno");
    expect(mapPathForLocale("/es/empleos-tecnologia/mexico/personas-y-rr-hh", "pt")).toBe(
      "/pt/vagas-tecnologia/mexico/pessoas-e-rh",
    );
    expect(mapPathForLocale("/pt/vagas-tecnologia/colombia/devops-sre", "en")).toBe(
      "/en/tech-jobs/colombia/devops-sre",
    );
  });

  it("leaves a three-segment path with an unknown job type to the plain prefix swap", () => {
    expect(mapPathForLocale("/en/tech-jobs/brazil/nothing", "es")).toBe("/es/tech-jobs/brazil/nothing");
  });

  it("falls through to a plain prefix swap for a non-country path", () => {
    expect(mapPathForLocale("/en/sources", "es")).toBe("/es/sources");
  });
});

describe("LocaleMenu", () => {
  // The query is read from the address when a language is chosen (not through `useSearchParams`, which would make the
  // static export prerender the button as a fallback), so the page's own query is set here.
  beforeEach(() => {
    window.history.replaceState(null, "", "/?page=2");
  });

  afterEach(() => {
    window.history.replaceState(null, "", "/");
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
    await user.click(screen.getByRole("button", { name: "English — Language" }));
    await user.click(screen.getByRole("option", { name: "Español" }));
    expect(push).toHaveBeenCalledWith("/es/empleos-tecnologia/brasil?page=2");
  });

  it("is reachable by role and labelled", () => {
    render(<LocaleMenu locale="es" />);
    expect(screen.getByRole("button", { name: "Español — Idioma" }).textContent).toBe("Español");
  });

  it("switching to another locale navigates to the same page, preserving the query", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Español — Idioma" }));
    await user.click(screen.getByRole("option", { name: "English" }));
    expect(push).toHaveBeenCalledWith("/en/sources?page=2");
  });

  it("keeps the address hash after the query, and adds no trailing # without one", async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, "", "/?page=2#countries");
    const { unmount } = render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Español — Idioma" }));
    await user.click(screen.getByRole("option", { name: "English" }));
    expect(push).toHaveBeenLastCalledWith("/en/sources?page=2#countries");
    unmount();
    window.history.replaceState(null, "", "/?page=2");
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Español — Idioma" }));
    await user.click(screen.getByRole("option", { name: "English" }));
    expect(push).toHaveBeenLastCalledWith("/en/sources?page=2");
  });

  it("persists the choice to localStorage", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Español — Idioma" }));
    await user.click(screen.getByRole("option", { name: "English" }));
    expect(window.localStorage.getItem("tl.locale")).toBe("en");
  });

  it("does not navigate when the current language is reselected", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Español — Idioma" }));
    await user.click(screen.getByRole("option", { name: "Español" }));
    expect(push).not.toHaveBeenCalled();
  });

  it("is operable by keyboard alone: Enter opens the list on the selected language, arrows move, Enter selects", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    const trigger = screen.getByRole("button", { name: "Español — Idioma" });
    trigger.focus();
    await user.keyboard("{Enter}");
    // The list opens with the selected language (Español) focused.
    expect(document.activeElement).toBe(screen.getByRole("option", { name: "Español" }));
    await user.keyboard("{ArrowUp}");
    expect(document.activeElement).toBe(screen.getByRole("option", { name: "English" }));
    await user.keyboard("{Enter}");
    expect(push).toHaveBeenCalledWith("/en/sources?page=2");
  });

  // docs/design/pages/NotFound.dc.html: a `aria-haspopup="listbox"` button and
  // a `role="listbox"` of `role="option"` rows, a check on the selected one.
  it("is a listbox: the button announces it, the selected option is marked and checked", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    const trigger = screen.getByRole("button", { name: "Español — Idioma" });
    expect(trigger.getAttribute("aria-haspopup")).toBe("listbox");
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    await user.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
    const listbox = screen.getByRole("listbox", { name: "Idioma" });
    expect(
      within(listbox)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["English", "Español", "Português"]);
    const selected = within(listbox).getByRole("option", { selected: true });
    expect(selected.textContent).toBe("Español");
    expect(selected.querySelector("svg")).not.toBeNull();
    expect(
      within(listbox)
        .getAllByRole("option")
        .filter((option) => option.querySelector("svg") !== null),
    ).toHaveLength(1);
  });

  it("Escape closes the list and returns focus to the button", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    const trigger = screen.getByRole("button", { name: "Español — Idioma" });
    await user.click(trigger);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("listbox")).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it("a click outside closes the list", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    await user.click(screen.getByRole("button", { name: "Español — Idioma" }));
    await user.click(document.body);
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("the button is a 44 px bordered control and the listbox is 200 px wide with the menu shadow", async () => {
    const user = userEvent.setup();
    render(<LocaleMenu locale="es" />);
    const trigger = screen.getByRole("button", { name: "Español — Idioma" });
    for (const token of ["h-11", "rounded-[10px]", "border", "bg-surface"]) {
      expect(trigger.className).toContain(token);
    }
    expect(trigger.querySelector("svg")).not.toBeNull();
    await user.click(trigger);
    const { className } = screen.getByRole("listbox");
    for (const token of ["w-[200px]", "rounded-[14px]", "shadow-menu", "p-1.5"]) {
      expect(className).toContain(token);
    }
    for (const option of screen.getAllByRole("option")) {
      expect(option.className).toContain("min-h-11");
    }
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
    await user.click(screen.getByRole("button", { name: "Español — Idioma" }));
    await user.click(screen.getByRole("option", { name: "English" }));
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
