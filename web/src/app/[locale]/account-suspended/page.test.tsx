import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { SUPPORTED_LOCALES } from "@/i18n/locales";

import AccountSuspendedPage, { generateMetadata } from "./page";

// The public header (composed in) calls Next's app-router hooks; this test renders no router.
vi.mock("next/navigation", () => ({
  usePathname: () => "/en/account-suspended",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

const HEADINGS = new Map<string, string>([
  ["en", "This account is suspended"],
  ["es", "Esta cuenta está suspendida"],
  ["pt", "Esta conta está suspensa"],
]);

describe("AccountSuspendedPage (v0-38)", () => {
  it.each(SUPPORTED_LOCALES)("shows the suspended notice, with no session, for %s", async (locale) => {
    render(await AccountSuspendedPage({ params: Promise.resolve({ locale }) }));
    expect(screen.getByRole("heading", { level: 1, name: HEADINGS.get(locale) ?? "" })).not.toBeNull();
    const main = within(screen.getByRole("main"));
    expect(main.getByRole("link", { name: "hola@techlatam.dev" }).getAttribute("href")).toBe(
      "mailto:hola@techlatam.dev",
    );
    expect(screen.getAllByRole("main")).toHaveLength(1);
  });

  it.each(SUPPORTED_LOCALES)(
    "titles the document with the suspended heading, and stays out of search results, for %s",
    async (locale) => {
      const metadata = await generateMetadata({ params: Promise.resolve({ locale }) });
      expect(metadata.title).toBe(HEADINGS.get(locale));
      expect(metadata.robots).toStrictEqual({ index: false, follow: false });
    },
  );

  it("makes no request of any kind: it is reached after the session has ended", async () => {
    const fetchMock = vi.fn<typeof fetch>();
    vi.stubGlobal("fetch", fetchMock);
    render(await AccountSuspendedPage({ params: Promise.resolve({ locale: "en" }) }));
    vi.unstubAllGlobals();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
