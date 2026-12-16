import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

import { WaitlistNotice } from "./waitlist-notice";

// The public header (composed in) calls Next's app-router hooks; this test renders no router.
vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

const OWN_EMAIL = "own@example.test";

function show(locale: Locale = "en", insideMain = false, onSignOut = vi.fn(), position?: number): void {
  render(
    <WaitlistNotice
      locale={locale}
      email={OWN_EMAIL}
      position={position}
      onSignOut={onSignOut}
      insideMain={insideMain}
    />,
  );
}

describe("WaitlistNotice (FR-015, SC-008)", () => {
  it("shows the badge, the heading, the person's own email, the meanwhile line and both links", () => {
    show();
    expect(screen.getByText("You are on the waitlist")).not.toBeNull();
    expect(screen.getByRole("heading", { level: 1, name: "Thanks for signing up" })).not.toBeNull();
    expect(screen.getByText(/you’ll have full access the next time you sign in with own@example\.test/)).not.toBeNull();
    expect(screen.getByText(/Meanwhile you can browse the jobs by country/)).not.toBeNull();
    const main = within(screen.getByRole("main"));
    expect(main.getByRole("link", { name: "Jobs by country" }).getAttribute("href")).toBe("/en/countries");
    expect(main.getByRole("link", { name: "Sources" }).getAttribute("href")).toBe("/en/sources");
  });

  it("shows the place in line when the API returns one, and no place block when it does not", () => {
    show("en", false, vi.fn(), 7);
    expect(screen.getByText("Your place")).not.toBeNull();
    expect(screen.getByText("#7")).not.toBeNull();
  });

  it("shows no place block without a position", () => {
    show();
    expect(screen.queryByText("Your place")).toBeNull();
    expect(screen.queryByText(/^#\d/)).toBeNull();
  });

  it("shows no email other than the person's own, and no id", () => {
    show();
    // The footer's general contact address is not a person's; the person's own is the only one in the card.
    expect(within(screen.getByRole("main")).queryAllByText(/@/)).toHaveLength(1);
    // Whole words, so "xown@example.test" or "own@example.testx" next to it would not pass; the copy's own trailing
    // punctuation ("...sign in with own@example.test.") is not part of the address.
    // Read per element: textContent joins neighbouring blocks with no space ("...own@example.test.Meanwhile").
    const emails = within(screen.getByRole("main"))
      .queryAllByText(/@/)
      .flatMap((element) => element.textContent.split(/\s+/))
      .map((word) => word.replace(/[.,;:!?)]$/, ""))
      .filter((word) => word.includes("@"));
    expect(emails).toContain(OWN_EMAIL);
  });

  it.each(SUPPORTED_LOCALES)("leaves out the place number in %s", (locale) => {
    show(locale);
    const main = screen.getByRole("main");
    expect(main.textContent).not.toMatch(/#\s*\d/);
    expect(main.textContent).not.toMatch(/\d/);
    expect(main.textContent.toLowerCase()).not.toMatch(/your place|tu posición|sua posição|número de/);
  });

  it("uses the warning tokens for the badge, with a word and an icon, and no accent tokens on the card", () => {
    show();
    const badge = screen.getByText("You are on the waitlist");
    expect(badge.className).toContain("bg-warning-soft");
    expect(badge.className).toContain("text-warning");
    expect(badge.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
    const card = screen.getByRole("heading", { level: 1 }).parentElement;
    expect(card?.innerHTML).not.toMatch(/accent/);
  });

  it("lays the badge out as a left-aligned bar across the card's width, as in Waitlist.dc.html", () => {
    show();
    const badge = screen.getByText("You are on the waitlist");
    const card = screen.getByRole("heading", { level: 1 }).parentElement;
    // A direct child of the card's flex column stretches to its full width unless something shrinks or moves it.
    expect(badge.parentElement).toBe(card);
    expect(card?.className).toContain("flex-col");
    expect(card?.className).not.toMatch(/(^|\s)items-/);
    expect(badge.className).not.toMatch(/(^|\s)(self-|justify-|text-center|w-|max-w-|mx-)/);
  });

  it("keeps a sign-out control that calls the sign-out handler", async () => {
    const onSignOut = vi.fn();
    show("en", false, onSignOut);
    await userEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(onSignOut).toHaveBeenCalledTimes(1);
  });

  it("gives every control a 44 px minimum height", () => {
    show();
    const main = within(screen.getByRole("main"));
    for (const control of [
      main.getByRole("link", { name: "Jobs by country" }),
      main.getByRole("link", { name: "Sources" }),
      main.getByRole("button", { name: "Sign out" }),
    ]) {
      expect(control.className).toContain("min-h-11");
    }
  });

  it("brings the public header and footer, and one main, when nothing surrounds it", () => {
    show();
    expect(screen.getByRole("banner")).not.toBeNull();
    expect(screen.getByRole("contentinfo")).not.toBeNull();
    expect(screen.getAllByRole("main")).toHaveLength(1);
  });

  it("adds no header, footer or main of its own on the sign-in page, which already has them", () => {
    show("en", true);
    expect(screen.queryByRole("banner")).toBeNull();
    expect(screen.queryByRole("contentinfo")).toBeNull();
    expect(screen.queryByRole("main")).toBeNull();
    expect(screen.getByRole("heading", { level: 1, name: "Thanks for signing up" })).not.toBeNull();
  });

  it.each([
    ["es", "Estás en la lista de espera", "Gracias por registrarte", "Fuentes"],
    ["pt", "Você está na lista de espera", "Obrigado por se cadastrar", "Fontes"],
  ] as const)("is translated in %s", (locale, badge, heading, sources) => {
    show(locale);
    expect(screen.getByText(badge)).not.toBeNull();
    expect(screen.getByRole("heading", { level: 1, name: heading })).not.toBeNull();
    expect(within(screen.getByRole("main")).getByRole("link", { name: sources }).getAttribute("href")).toBe(
      `/${locale}/sources`,
    );
  });
});
