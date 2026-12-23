process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { SessionProvider } from "@/components/providers/session-provider";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { mockTransport, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";

import { PauseCard } from "./pause-card";

// Every case runs in each language; the expected words come from the dictionary, never from English literals (FR-003).
const LOCALES = ["en", "es", "pt"] as const satisfies readonly Locale[];
const pause = (locale: Locale, key: "heading" | "body" | "button" | "pausedBody" | "error"): string =>
  t(locale, "privacy", `privacy.pause.${key}`);
const resume = (locale: Locale): string => t(locale, "account", "paused.resume");

function renderCard(locale: Locale = "en") {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <PauseCard locale={locale} />
    </QueryClientProvider>,
  );
}

function paths(spy: { mock: { calls: unknown[][] } }, route: string): number {
  return spy.mock.calls.filter(([path, method]) => `${String(method).toUpperCase()} ${String(path)}` === route).length;
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe.each(LOCALES)("the Pause my account card (Privacy.dc.html:49), %s", (locale) => {
  it("shows the drawn title, sentence and a secondary Pause button", () => {
    renderCard(locale);
    expect(screen.getByRole("heading", { level: 2, name: pause(locale, "heading") })).toBeTruthy();
    expect(screen.getByText(pause(locale, "body"))).toBeTruthy();
    const button = screen.getByRole("button", { name: pause(locale, "button") });
    expect(button.className).toContain("bg-surface"); // the secondary look, not the primary one
    expect(screen.queryByRole("button", { name: resume(locale) })).toBeNull();
  });

  it("pauses at once, with no dialog, and asks the endpoint exactly once", async () => {
    const user = userEvent.setup();
    // The pause answer is held until the test lets it go, so "pending" lasts exactly as long as the assertions need.
    const real = mockTransport.request.bind(mockTransport);
    let release = (): void => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const spy = vi.spyOn(mockTransport, "request").mockImplementation(async (path, method, init) => {
      if (`${method.toUpperCase()} ${path}` === "POST /v1/me/pause") await gate;
      return real(path, method, init);
    });
    renderCard(locale);
    await user.click(await screen.findByRole("button", { name: pause(locale, "button") }));
    // Pending: the label is unchanged, the button is aria-disabled, a second press asks nothing.
    const pending = screen.getByRole("button", { name: pause(locale, "button") });
    await waitFor(() => {
      expect(pending.getAttribute("aria-disabled")).toBe("true");
    });
    await user.click(pending);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    release();
    await screen.findByRole("button", { name: resume(locale) });
    expect(paths(spy, "POST /v1/me/pause")).toBe(1);
  });

  it("shows the paused state with Resume, and Resume takes the card back", async () => {
    const user = userEvent.setup();
    const spy = vi.spyOn(mockTransport, "request");
    renderCard(locale);
    await user.click(screen.getByRole("button", { name: pause(locale, "button") }));
    expect(await screen.findByText(pause(locale, "pausedBody"))).toBeTruthy();
    expect(screen.getByRole("heading", { name: pause(locale, "heading") })).toBeTruthy();
    expect(screen.queryByRole("button", { name: pause(locale, "button") })).toBeNull();
    await user.click(screen.getByRole("button", { name: resume(locale) }));
    await screen.findByRole("button", { name: pause(locale, "button") });
    expect(screen.getByText(pause(locale, "body"))).toBeTruthy();
    expect(paths(spy, "POST /v1/me/resume")).toBe(1);
  });

  it("says so inline when the pause fails, and stays pausable", async () => {
    const user = userEvent.setup();
    setMockRouteFailure("POST /v1/me/pause", { status: 500, code: "internal", message: "no" });
    renderCard(locale);
    await user.click(screen.getByRole("button", { name: pause(locale, "button") }));
    expect((await screen.findByRole("alert")).textContent).toBe(pause(locale, "error"));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: pause(locale, "button") }).getAttribute("aria-disabled")).toBeNull();
    });
  });
});

// FR-001: the banner and the card both offer Resume on the Privacy center; their names differ and both start with it.
describe.each(LOCALES)("the Resume buttons on the Privacy center of a paused account, %s", (locale) => {
  it("are told apart by name: the banner's adds its sentence, the card's is the label alone", async () => {
    await mockTransport.request("/v1/me/pause", "post");
    render(
      <QueryClientProvider client={new QueryClient()}>
        <SessionProvider locale={locale}>
          <PauseCard locale={locale} />
        </SessionProvider>
      </QueryClientProvider>,
    );
    const banner = within(await screen.findByTestId("paused-banner")).getByRole("button");
    const card = within(screen.getByTestId("pause-card")).getByRole("button");
    expect(screen.getByRole("button", { name: `${resume(locale)} ${t(locale, "account", "paused.banner")}` })).toBe(
      banner,
    );
    expect(screen.getByRole("button", { name: resume(locale) })).toBe(card);
  });
});
