process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it } from "vitest";

import { clearMockRouteFailure, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";
import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import type { components } from "@/types/api";

import { useJobStatus } from "./use-job-status";

type ApplicationStatus = components["schemas"]["ApplicationStatus"];

const ID = at(jobRecords, 3).job.id;

function render(job: { id: string; status?: ApplicationStatus }) {
  const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  return renderHook(() => useJobStatus(job), {
    wrapper: ({ children }: { children: ReactNode }) => createElement(QueryClientProvider, { client }, children),
  });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("useJobStatus reads the status from the job the API returned (v0-33 FR-004)", () => {
  it("shows the job's own status with no mutation and no client state, as after a reload", () => {
    expect(render({ id: ID, status: "applied" }).result.current.status).toBe("applied");
    expect(render({ id: ID, status: "discarded" }).result.current.status).toBe("discarded");
    expect(render({ id: ID }).result.current.status).toBeUndefined();
    expect(render({ id: ID, status: "new" }).result.current.status).toBeUndefined();
  });

  it("shows the requested status while the change is pending, then the job's own", async () => {
    setMockLatencyMs(200);
    const { result } = render({ id: ID, status: "saved" });

    act(() => {
      result.current.setStatus("applied");
    });
    await waitFor(() => {
      expect(result.current.isPending).toBe(true);
    });
    expect(result.current.status).toBe("applied");

    await waitFor(() => {
      expect(result.current.isPending).toBe(false);
    });
    // The prop is the (not yet refetched) job: what the API returns is the only source once nothing is pending.
    expect(result.current.status).toBe("saved");
  });

  it("falls back to the job's status and reports the error when the change fails", async () => {
    setMockRouteFailure("PATCH /v1/jobs/{id}/status", { status: 503, code: "paused" });
    try {
      const { result } = render({ id: ID, status: "saved" });
      act(() => {
        result.current.setStatus("applied");
      });
      await waitFor(() => {
        expect(result.current.isError).toBe(true);
      });
      expect(result.current.status).toBe("saved");
    } finally {
      clearMockRouteFailure("PATCH /v1/jobs/{id}/status");
    }
  });
});
