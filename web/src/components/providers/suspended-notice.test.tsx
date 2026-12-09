import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

import { SuspendedNotice } from "./suspended-notice";

// The public header (composed in) calls Next's app-router hooks; this test renders no router.
vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

const HEADINGS = new Map<Locale, string>([
  ["en", "This account is suspended"],
  ["es", "Esta cuenta está suspendida"],
  ["pt", "Esta conta está suspensa"],
]);

describe("SuspendedNotice (FR-007)", () => {
  it("says the account is suspended and gives a support line, with the page's own header and footer", () => {
    render(<SuspendedNotice locale="en" insideMain={false} />);
    expect(screen.getByRole("heading", { level: 1, name: "This account is suspended" })).not.toBeNull();
    const main = within(screen.getByRole("main"));
    expect(main.getByText("Account suspended")).not.toBeNull();
    expect(main.getByText(/If you think this is a mistake, write to us/)).not.toBeNull();
    expect(main.getByRole("link", { name: "hola@techlatam.dev" }).getAttribute("href")).toBe(
      "mailto:hola@techlatam.dev",
    );
    expect(main.getByRole("link", { name: "Back to home" }).getAttribute("href")).toBe("/en");
    expect(screen.getByRole("banner")).not.toBeNull();
  });

  it("renders only the card inside the sign-in page, which already has a main", () => {
    render(
      <main>
        <SuspendedNotice locale="en" insideMain />
      </main>,
    );
    expect(screen.getAllByRole("main")).toHaveLength(1);
    expect(screen.getByRole("heading", { name: "This account is suspended" })).not.toBeNull();
  });

  it("has no signed-in chrome and no account detail: no sign-out, no email", () => {
    render(<SuspendedNotice locale="en" insideMain={false} />);
    expect(screen.queryByRole("button", { name: /sign out/i })).toBeNull();
    expect(screen.queryByText(/@example/)).toBeNull();
  });

  it.each(SUPPORTED_LOCALES)("is written in %s", (locale) => {
    render(<SuspendedNotice locale={locale} insideMain />);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(HEADINGS.get(locale));
  });
});
