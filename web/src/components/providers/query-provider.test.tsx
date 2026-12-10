import { QueryObserver } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api-client";

import { createQueryClient } from "./query-provider";

/** Subscribes a query that always fails with `error` and returns how many times it was fetched after the retries. */
async function fetchesBeforeGivingUp(error: Error): Promise<number> {
  const client = createQueryClient();
  const queryFn = vi.fn<() => Promise<never>>().mockRejectedValue(error);
  const unsubscribe = new QueryObserver(client, { queryKey: ["probe"], queryFn }).subscribe(() => undefined);
  await vi.advanceTimersByTimeAsync(60_000);
  unsubscribe();
  client.clear();
  return queryFn.mock.calls.length;
}

describe("createQueryClient: the default retry", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("fetches a 409 profile_required exactly once (NFR-002)", async () => {
    expect(await fetchesBeforeGivingUp(new ApiError(409, "profile_required", "Save your profile first."))).toBe(1);
  });

  it("still retries any other error, three times", async () => {
    expect(await fetchesBeforeGivingUp(new ApiError(500, "internal", "Boom."))).toBe(4);
    expect(await fetchesBeforeGivingUp(new ApiError(409, "something_else", "Conflict."))).toBe(4);
    expect(await fetchesBeforeGivingUp(new TypeError("network"))).toBe(4);
  });
});
