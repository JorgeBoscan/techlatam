process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { SessionContextValue } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";
import { ApiError } from "@/lib/api-client";

import { AppShell } from "./app-shell";

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/applications",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

function renderWithSession(value: SessionContextValue) {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <SessionContext.Provider value={value}>
        <AppShell locale="en">
          <div>page content</div>
        </AppShell>
      </SessionContext.Provider>
    </QueryClientProvider>,
  );
}

const ORIGINAL_LOCATION = window.location;
const replaceSpy = vi.fn();

function setSearch(search: string): void {
  Object.defineProperty(window, "location", { configurable: true, value: { replace: replaceSpy, search } });
}

beforeEach(() => {
  replaceSpy.mockClear();
  // A bare stand-in object, not a spread of the real `Location` (spreading
  // a class instance loses its prototype) — the guard only ever calls
  // `.replace()`, so that is the only member this test needs.
  Object.defineProperty(window, "location", {
    configurable: true,
    value: { replace: replaceSpy, search: "" },
  });
});

afterEach(() => {
  Object.defineProperty(window, "location", { configurable: true, value: ORIGINAL_LOCATION });
});

/**
 * T062: the client-side route guard is a user-experience convenience,
 * not authorisation (see app-shell.tsx's `SignedInGate` comment) — these
 * tests exercise its mechanics: redirect-with-return-path on "signed
 * out" (a 401, WP06's stand-in for that state), an inline explanation
 * on a real service error, nothing user-specific while loading, and the
 * normal shell once a session resolves.
 */
describe("AppShell's signed-in guard (T062)", () => {
  it("redirects to sign-in with a return path when the session query reports 401 (signed out)", async () => {
    renderWithSession({
      session: undefined,
      isLoading: false,
      error: new ApiError(401, "no_session", "no session"),
      signOut: vi.fn(),
    });

    await waitFor(() => {
      expect(replaceSpy).toHaveBeenCalledWith("/en/sign-in?return=%2Fen%2Fapplications");
    });
    expect(screen.queryByText("page content")).toBeNull();
  });

  it("keeps the query string in the return path, so a page like /oauth?request=… survives sign-in", async () => {
    setSearch("?request=abc-123");
    renderWithSession({
      session: undefined,
      isLoading: false,
      error: new ApiError(401, "no_session", "no session"),
      signOut: vi.fn(),
    });

    await waitFor(() => {
      expect(replaceSpy).toHaveBeenCalledWith("/en/sign-in?return=%2Fen%2Fapplications%3Frequest%3Dabc-123");
    });
  });

  it("renders nothing user-specific while the session is loading — no flash of a signed-out layout", () => {
    renderWithSession({ session: undefined, isLoading: true, error: undefined, signOut: vi.fn() });
    expect(screen.queryByText("page content")).toBeNull();
    expect(replaceSpy).not.toHaveBeenCalled();
  });

  it("explains a real service error in place rather than redirecting (e.g. the kill switch's 503)", () => {
    renderWithSession({
      session: undefined,
      isLoading: false,
      error: new ApiError(503, "paused", "paused"),
      signOut: vi.fn(),
    });
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Something went wrong");
    expect(replaceSpy).not.toHaveBeenCalled();
    expect(screen.queryByText("page content")).toBeNull();
  });

  it("renders the shell and the page content once a session resolves", () => {
    renderWithSession({
      session: {
        identity: { id: "00000000-0000-4000-8000-000000000101", email: "ana.sample@example.test" },
        role: "user",
      },
      isLoading: false,
      error: undefined,
      signOut: vi.fn(),
    });
    expect(screen.getByText("page content")).not.toBeNull();
    expect(replaceSpy).not.toHaveBeenCalled();
  });
});
