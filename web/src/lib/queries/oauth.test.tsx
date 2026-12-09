process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { OAUTH_REQUEST_IDS } from "@/lib/api-mock/fixtures/oauth";

import { useDecideOAuthRequest, useOAuthRequest } from "./oauth";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

function wrapper({ children }: { children: ReactNode }): ReactNode {
  return <QueryClientProvider client={new QueryClient()}>{children}</QueryClientProvider>;
}

describe("OAuth request hooks", () => {
  it("reads one request, and does nothing without an id", async () => {
    const idle = renderHook(() => useOAuthRequest(undefined), { wrapper });
    expect(idle.result.current.fetchStatus).toBe("idle");

    const { result } = renderHook(() => useOAuthRequest(OAUTH_REQUEST_IDS.normal), { wrapper });
    await waitFor(() => {
      expect(result.current.data?.redirect_host).toBe("claude.ai");
    });
  });

  it("surfaces an unknown request as a 404 ApiError without retrying", async () => {
    const { result } = renderHook(() => useOAuthRequest("99999999-9999-4999-8999-999999999999"), { wrapper });
    await waitFor(() => {
      expect(result.current.error).toBeInstanceOf(ApiError);
    });
    expect((result.current.error as ApiError).status).toBe(404);
  });

  it("approve and deny each return the redirect the API built", async () => {
    const { result } = renderHook(() => useDecideOAuthRequest(), { wrapper });
    const id = OAUTH_REQUEST_IDS.normal;
    expect((await result.current.mutateAsync({ id, decision: "approve" })).redirect_to).toContain("code=");
    expect((await result.current.mutateAsync({ id, decision: "deny" })).redirect_to).toContain("error=access_denied");
  });
});
