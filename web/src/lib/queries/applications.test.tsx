process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { USER_INITIAL_STATUSES } from "@/lib/api-mock/fixtures/users";
import { normalizeForSearch, useApplications } from "@/lib/queries/applications";
import { useSetJobStatus } from "@/lib/queries/jobs";

function renderWithClient<T>(hook: () => T, client: QueryClient) {
  return renderHook(hook, {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("useApplications (FR-038/FR-039, review cycle 1 finding 1)", () => {
  it("surfaces the mock store's seeded statuses, not an empty map", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useApplications({ showClosed: true }), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    // The seeded fixture (`USER_INITIAL_STATUSES`) is six jobs across all
    // five statuses with two closed — previously this returned 0 because
    // the queryFn was `Promise.resolve({})`.
    expect(result.current.applications).toHaveLength(USER_INITIAL_STATUSES.length);
  });

  it("hides closed jobs unless showClosed is set, against the seeded fixture", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useApplications({}), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    const closedSeeded = USER_INITIAL_STATUSES.filter(
      ([, status]) => status === "rejected" || status === "discarded",
    ).length;
    expect(result.current.applications).toHaveLength(USER_INITIAL_STATUSES.length - closedSeeded);
  });

  it("fetches the jobs list exactly once regardless of which filters are passed (finding 4)", async () => {
    const client = new QueryClient();

    function TwoFilterCombos(): null {
      useApplications({ showClosed: true });
      useApplications({ showClosed: false, status: ["applied"] });
      return null;
    }
    render(
      <QueryClientProvider client={client}>
        <TwoFilterCombos />
      </QueryClientProvider>,
    );

    await waitFor(() => {
      expect(client.getQueryCache().findAll({ queryKey: ["applications", "list"] })).toHaveLength(1);
    });
  });
});

describe("normalizeForSearch (T084)", () => {
  it("strips combining diacritics so an unaccented query finds an accented title", () => {
    expect(normalizeForSearch("José")).toBe(normalizeForSearch("jose"));
    expect(normalizeForSearch("José").includes(normalizeForSearch("jose"))).toBe(true);
  });

  it("is case-insensitive independently of accents", () => {
    expect(normalizeForSearch("SÃO PAULO")).toBe(normalizeForSearch("são paulo"));
  });
});

describe("useApplications search (T084)", () => {
  it("filters by a case-insensitive title/company match against the loaded set", async () => {
    const client = new QueryClient();
    const seededId = USER_INITIAL_STATUSES[0]?.[0];
    if (!seededId) throw new Error("fixture must seed at least one status");
    const seededRecord = jobRecords.find((record) => record.job.id === seededId);
    if (!seededRecord) throw new Error("seeded job id must exist in jobRecords");
    const needle = seededRecord.job.title.slice(0, 10).toUpperCase();

    const { result } = renderWithClient(() => useApplications({ q: needle, showClosed: true }), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.applications.some((entry) => entry.job.id === seededId)).toBe(true);
  });

  it("returns no matches for a query that matches nothing loaded", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useApplications({ q: "zzz-no-such-job-zzz", showClosed: true }), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.applications).toHaveLength(0);
  });
});

describe("the status comes from the API's jobs (v0-33 FR-005)", () => {
  it("lists each job under the status its own response carries, with a brand-new client", async () => {
    const jobId = USER_INITIAL_STATUSES[0]?.[0];
    if (!jobId) throw new Error("fixture must seed at least one status");
    const setter = renderWithClient(() => useSetJobStatus(), new QueryClient());
    await setter.result.current.mutateAsync({ id: jobId, status: "applied" });
    setter.unmount();

    // A new client is a reload: nothing client-side remembers the change, only the API does.
    const after = renderWithClient(() => useApplications({ showClosed: true }), new QueryClient());
    await waitFor(() => {
      expect(after.result.current.isLoading).toBe(false);
    });
    expect(after.result.current.applications.find((entry) => entry.job.id === jobId)?.status).toBe("applied");
    for (const entry of after.result.current.applications) expect(entry.status).toBe(entry.job.status);
  });

  it("drops a job the API returns without a status", async () => {
    const withoutStatus = jobRecords.find((record) => !USER_INITIAL_STATUSES.some(([id]) => id === record.job.id))?.job;
    if (!withoutStatus) throw new Error("fixture without a status");

    const { result } = renderWithClient(() => useApplications({ showClosed: true }), new QueryClient());
    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });
    expect(result.current.applications.some((entry) => entry.job.id === withoutStatus.id)).toBe(false);
  });
});
