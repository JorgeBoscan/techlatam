import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { t } from "@/i18n/dictionaries";
import { REFRESH_TOKEN_KEY } from "@/lib/auth/stored-session";

import { SessionLink } from "./session-link";

vi.mock("next/navigation", () => ({
  usePathname: () => "/es/sources",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

afterEach(() => {
  window.sessionStorage.clear();
  window.localStorage.clear();
});

// The hero's "Continue with Google" (its stage needs browser APIs jsdom lacks, so the button is rendered alone here;
// the e2e covers it on the built landing).
describe("SessionLink with the hero's labels", () => {
  const hero = (): React.ReactElement => (
    <SessionLink
      locale="pt"
      className=""
      labels={{ signedOut: t("pt", "landing", "hero.ctaSignIn"), signedIn: t("pt", "landing", "hero.ctaToday") }}
      icon={<svg aria-hidden="true" />}
    />
  );

  it("signed out: Continue with Google to sign-in; signed in: Go to Today, in PT", async () => {
    const { unmount } = render(hero());
    expect(screen.getByRole("link", { name: "Continuar com o Google" }).getAttribute("href")).toBe("/pt/sign-in");
    unmount();
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    render(hero());
    const today = await screen.findByRole("link", { name: "Ir para Hoje" });
    expect(today.getAttribute("href")).toBe("/pt/today");
    // The sign-in mark goes with the sign-in action: signed in, the only icon is in the hidden signed-out label.
    expect(today.querySelectorAll("svg")).toHaveLength(1);
    expect(today.querySelector("svg")?.closest("[aria-hidden='true'].invisible")).not.toBeNull();
    expect(screen.queryByRole("link", { name: "Continuar com o Google" })).toBeNull();
  });
});
