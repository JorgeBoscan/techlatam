process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { SessionProvider } from "@/components/providers/session-provider";
import { mockTransport, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";

import { PauseCard } from "./pause-card";

function renderCard() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <PauseCard locale="en" />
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

describe("the Pause my account card (Privacy.dc.html:49)", () => {
  it("shows the drawn title, sentence and a secondary Pause button", () => {
    renderCard();
    expect(screen.getByRole("heading", { level: 2, name: "Pause my account" })).toBeTruthy();
    expect(screen.getByText("No ranking, emails or processing until you come back.")).toBeTruthy();
    const button = screen.getByRole("button", { name: "Pause" });
    expect(button.className).toContain("bg-surface"); // the secondary look, not the primary one
    expect(screen.queryByRole("button", { name: "Resume" })).toBeNull();
  });

  it("pauses at once, with no dialog, and asks the endpoint exactly once", async () => {
    const user = userEvent.setup();
    setMockLatencyMs(30);
    const spy = vi.spyOn(mockTransport, "request");
    renderCard();
    await user.click(screen.getByRole("button", { name: "Pause" }));
    // Pending: the label is unchanged, the button is aria-disabled, a second press asks nothing.
    const pending = screen.getByRole("button", { name: "Pause" });
    expect(pending.getAttribute("aria-disabled")).toBe("true");
    await user.click(pending);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    await screen.findByRole("button", { name: "Resume" });
    expect(paths(spy, "POST /v1/me/pause")).toBe(1);
  });

  it("shows the paused state with Resume, and Resume takes the card back", async () => {
    const user = userEvent.setup();
    const spy = vi.spyOn(mockTransport, "request");
    renderCard();
    await user.click(screen.getByRole("button", { name: "Pause" }));
    expect(await screen.findByText("Your account is paused. Nothing is processed until you resume.")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Pause my account" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Resume" }));
    await screen.findByRole("button", { name: "Pause" });
    expect(screen.getByText("No ranking, emails or processing until you come back.")).toBeTruthy();
    expect(paths(spy, "POST /v1/me/resume")).toBe(1);
  });

  it("says so inline when the pause fails, and stays pausable", async () => {
    const user = userEvent.setup();
    setMockRouteFailure("POST /v1/me/pause", { status: 500, code: "internal", message: "no" });
    renderCard();
    await user.click(screen.getByRole("button", { name: "Pause" }));
    expect((await screen.findByRole("alert")).textContent).toBe("We couldn’t update your account. Try again.");
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Pause" }).getAttribute("aria-disabled")).toBeNull();
    });
  });
});

// FR-001: the banner and the card both offer Resume on the Privacy center; their names differ and both start with it.
describe("the Resume buttons on the Privacy center of a paused account", () => {
  it("are told apart by name: the banner's adds its sentence, the card's is the label alone", async () => {
    await mockTransport.request("/v1/me/pause", "post");
    render(
      <QueryClientProvider client={new QueryClient()}>
        <SessionProvider locale="en">
          <PauseCard locale="en" />
        </SessionProvider>
      </QueryClientProvider>,
    );
    const banner = within(await screen.findByTestId("paused-banner")).getByRole("button");
    const card = within(screen.getByTestId("pause-card")).getByRole("button");
    expect(screen.getByRole("button", { name: "Resume Your account is paused." })).toBe(banner);
    expect(screen.getByRole("button", { name: "Resume" })).toBe(card);
  });
});
