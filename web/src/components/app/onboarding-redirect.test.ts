import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api-client";
import type { components } from "@/types/api";

import { useProfileRedirect } from "./onboarding-redirect";

type Session = components["schemas"]["Session"];

const replaceMock = vi.fn();
let mockSession: Session | undefined;
const refetchSession = vi.fn<() => Promise<void>>();

vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: replaceMock }) }));
vi.mock("@/lib/queries/me", () => ({ useSession: () => ({ data: mockSession }) }));

function session(complete: boolean, hasProfile = complete): Session {
  return {
    id: "00000000-0000-4000-8000-000000000101",
    email: "ana@example.test",
    role: "user",
    status: "active",
    locale: "en",
    theme: "system",
    onboarding: {
      has_profile: hasProfile,
      has_preferences: complete,
      profile_source: hasProfile ? "form" : null,
      profile_complete: complete,
    },
  };
}

function wrapper({ children }: { children: ReactNode }): ReactNode {
  const client = new QueryClient();
  client.refetchQueries = refetchSession;
  return createElement(QueryClientProvider, { client }, children);
}

const PROFILE_REQUIRED = new ApiError(409, "profile_required", "Save your profile first.");

beforeEach(() => {
  replaceMock.mockReset();
  refetchSession.mockReset().mockResolvedValue(undefined);
  mockSession = undefined;
});

describe("useProfileRedirect: Today and My applications send an incomplete profile to onboarding (FR-012)", () => {
  it.each([
    ["no profile", session(false)],
    ["an old profile without a country (a profile that is not complete)", session(false, true)],
  ])("%s: replaces to onboarding step 1 and says so, so the page paints no error", (_name, data) => {
    mockSession = data;
    const { result } = renderHook(() => useProfileRedirect("en"), { wrapper });
    expect(result.current).toBe(true);
    expect(replaceMock).toHaveBeenCalledExactlyOnceWith("/en/onboarding");
  });

  it("a complete profile renders the page: no redirect", () => {
    mockSession = session(true);
    const { result } = renderHook(() => useProfileRedirect("es"), { wrapper });
    expect(result.current).toBe(false);
    expect(replaceMock).not.toHaveBeenCalled();
  });

  it("does nothing while the session is still loading", () => {
    const { result } = renderHook(() => useProfileRedirect("en"), { wrapper });
    expect(result.current).toBe(false);
    expect(replaceMock).not.toHaveBeenCalled();
  });

  it("a 409 profile_required from a stale session refreshes the session, then redirects", async () => {
    mockSession = session(true);
    const { result } = renderHook(() => useProfileRedirect("pt", PROFILE_REQUIRED), { wrapper });
    expect(result.current).toBe(true);
    await waitFor(() => {
      expect(replaceMock).toHaveBeenCalledExactlyOnceWith("/pt/onboarding");
    });
    expect(refetchSession).toHaveBeenCalledTimes(1);
  });

  it("any other error is not a redirect (the page keeps its own error state)", () => {
    mockSession = session(true);
    for (const error of [new ApiError(500, "internal", "x"), new ApiError(409, "other", "x"), new Error("x")]) {
      const { result } = renderHook(() => useProfileRedirect("en", error), { wrapper });
      expect(result.current).toBe(false);
    }
    expect(replaceMock).not.toHaveBeenCalled();
  });
});
