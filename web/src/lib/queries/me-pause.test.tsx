process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { useResumeService } from "@/lib/queries/admin";
import { keys } from "@/lib/queries/keys";
import { usePauseAccount, useResumeAccount, useSession } from "@/lib/queries/me";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

function setup() {
  const client = new QueryClient();
  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  return { client, wrapper };
}

describe("usePauseAccount and useResumeAccount (F21)", () => {
  it("write the answer's status into the session, and resuming reloads every other query", async () => {
    const { client, wrapper } = setup();
    const session = renderHook(() => useSession(), { wrapper });
    await waitFor(() => {
      expect(session.result.current.data?.status).toBe("active");
    });
    client.setQueryData(["other"], 1);
    const pause = renderHook(() => usePauseAccount(), { wrapper });
    const resume = renderHook(() => useResumeAccount(), { wrapper });

    await act(() => pause.result.current.mutateAsync());
    expect(client.getQueryData<{ status: string }>(keys.me.session())?.status).toBe("paused");
    expect(client.getQueryState(["other"])?.isInvalidated).toBe(false); // pausing leaves the cache alone

    await act(() => resume.result.current.mutateAsync());
    expect(client.getQueryData<{ status: string }>(keys.me.session())?.status).toBe("active");
    expect(client.getQueryState(["other"])?.isInvalidated).toBe(true); // the pages the pause refused read again
  });
});

describe("useResumeService (F21)", () => {
  it("reads the overview's metrics again afterwards", async () => {
    setMockRole("admin");
    const { client, wrapper } = setup();
    client.setQueryData(["admin", "metrics"], { stale: true });
    const hook = renderHook(() => useResumeService(), { wrapper });
    expect(client.getQueryState(["admin", "metrics"])?.isInvalidated).toBe(false);
    await act(() => hook.result.current.mutateAsync());
    expect(client.getQueryState(["admin", "metrics"])?.isInvalidated).toBe(true);
  });
});
