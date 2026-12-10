process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import type * as Navigation from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { USER_PREFERENCES, USER_PROFILE } from "@/lib/api-mock/fixtures/users";

import { stubViewport } from "../list/stub-viewport";
import { ApplicationsView } from "./applications-view";

const replaceMock = vi.fn();
vi.mock("next/navigation", async (importOriginal) => ({
  ...(await importOriginal<typeof Navigation>()),
  useRouter: () => ({ replace: replaceMock }),
  usePathname: () => "/en/applications",
  useSearchParams: () => new URLSearchParams(),
}));

function renderView(): void {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ApplicationsView locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  replaceMock.mockClear();
  resetMockState();
  stubViewport(true);
  setMockLatencyMs(0);
});

describe("ApplicationsView — no complete profile (FR-012)", () => {
  it("no profile: replaces to onboarding and never shows the error state", async () => {
    setMockRole("admin");
    renderView();
    await waitFor(() => {
      expect(replaceMock).toHaveBeenCalledWith("/en/onboarding");
    });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("a 409 profile_required from a stale session redirects too, with no error state", async () => {
    setMockRole("admin");
    await apiClient.request("/v1/me/profile", "put", { body: USER_PROFILE });
    await apiClient.request("/v1/me/preferences", "put", { body: USER_PREFERENCES });
    setMockRouteFailure("GET /v1/jobs", { status: 409, code: "profile_required" });
    renderView();
    await waitFor(() => {
      expect(replaceMock).toHaveBeenCalledWith("/en/onboarding");
    });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("a complete profile renders the page as before", async () => {
    renderView();
    await waitFor(() => {
      expect(screen.getByRole("heading", { level: 1 })).not.toBeNull();
    });
    expect(replaceMock).not.toHaveBeenCalled();
  });

  it("waits for the session: nothing of the page, least of all its empty state, shows before it answers", async () => {
    const request = apiClient.request.bind(apiClient);
    vi.spyOn(apiClient, "request").mockImplementation(((path: string, ...rest: unknown[]) =>
      path === "/v1/me"
        ? new Promise(() => undefined)
        : (request as (...args: unknown[]) => unknown)(path, ...rest)) as typeof apiClient.request);
    renderView();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
    vi.restoreAllMocks();
  });
});
