import { render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import MaintenancePage from "./page";

afterEach(() => {
  window.localStorage.clear();
});

// T041 validation: "its header offers only the paused-safe options, and each one works" — decision 34. This is the
// test that would fail if Today, Countries or Connect your AI (none of which do anything while paused) were ever added
// back to this header, which is the one real way this property can regress.
describe("MaintenancePage", () => {
  it("offers only the logo and Sign in in its header to a visitor, for every locale", async () => {
    for (const locale of ["en", "es", "pt"] as const) {
      const page = await MaintenancePage({ params: Promise.resolve({ locale }) });
      const { unmount } = render(page);
      const header = screen.getByRole("banner");
      await waitFor(() => {
        expect(within(header).getAllByRole("link")).toHaveLength(2);
      });
      const [home, signIn] = within(header).getAllByRole("link");
      expect(home?.getAttribute("href")).toBe(`/${locale}`);
      expect(signIn?.getAttribute("href")).toBe(`/${locale}/sign-in`);
      expect(within(header).queryByRole("button")).toBeNull();
      for (const forbidden of ["How it works", "Countries", "Connect your AI", "Cómo funciona", "Países"]) {
        expect(within(header).queryByRole("link", { name: forbidden })).toBeNull();
      }
      unmount();
    }
  });

  it("shows the avatar, not Sign in, to a browser with a saved sign-in", async () => {
    window.localStorage.setItem("techlatam.refresh_token", "refresh-token");
    window.localStorage.setItem("techlatam.session_hint", '{"signedIn":true,"initial":"J","role":"user"}');
    render(await MaintenancePage({ params: Promise.resolve({ locale: "en" }) }));
    const header = screen.getByRole("banner");
    await waitFor(() => {
      expect(within(header).queryByRole("link", { name: "Sign in" })).toBeNull();
    });
    expect(within(header).getByRole("button", { name: /^J\s*—\s*Account menu$/ })).toBeDefined();
  });
});
