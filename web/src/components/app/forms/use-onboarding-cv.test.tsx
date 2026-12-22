process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type MockInstance, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";

import { useOnboardingCv } from "./use-onboarding-cv";

// The CV read hands its answer (CV part and contact details) to the caller and keeps nothing: the contact details never
// stay in the browser's request cache (guardrail: contact details are only returned to the browser). Fake values only.

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/en/onboarding",
  useSearchParams: () => new URLSearchParams("method=upload"),
}));

const CONTACT = { name: "Ana Example", email: "ana@example.com", phone: "+00 000 000" };
const CONTACT_VALUES = Object.values(CONTACT);

let requests: MockInstance<typeof apiClient.request>;

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  requests = vi.spyOn(apiClient, "request");
});
afterEach(() => {
  requests.mockRestore();
});

/** Everything the mutation cache still holds, as the page's devtools would show it. */
const mutationCacheText = (client: QueryClient): string =>
  JSON.stringify(
    client
      .getMutationCache()
      .getAll()
      .map((m) => m.state),
  );

/** The reset hands the entry to the cache's collector, which runs a tick later (`gcTime: 0`): wait for it, then look. */
async function expectNoContact(client: QueryClient): Promise<void> {
  await waitFor(() => {
    expect(client.getMutationCache().getAll()).toHaveLength(0);
  });
  for (const value of CONTACT_VALUES) expect(mutationCacheText(client)).not.toContain(value);
}

async function readOnce(answer: () => Promise<unknown>) {
  requests.mockImplementation((path) => (path === "/v1/ai-run/cv" ? answer() : new Promise(() => undefined)));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const setFill = vi.fn();
  const { result } = renderHook(() => useOnboardingCv({ setValues: vi.fn(), setFill, leave: vi.fn() }), {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
  act(() => {
    result.current.pick(new File(["x"], "cv.pdf", { type: "application/pdf" }));
  });
  await waitFor(() => {
    expect(result.current.file).toBeDefined();
  });
  act(() => {
    result.current.read();
  });
  return { client, result, setFill };
}

describe("useOnboardingCv: the read leaves no contact details in the mutation cache", () => {
  it("after a successful read the card has the contact and the cache holds none of it", async () => {
    const { client, setFill } = await readOnce(() =>
      Promise.resolve({ profile_cv_part: { skills: [{ name: "Go" }] }, contact: CONTACT }),
    );
    await waitFor(() => {
      expect(setFill).toHaveBeenCalledWith(expect.objectContaining({ contact: CONTACT }));
    });
    await expectNoContact(client);
  });

  it("after a failed read the cache holds none either", async () => {
    const { client, result } = await readOnce(() => Promise.reject(new ApiError(500, "internal", "x", undefined)));
    await waitFor(() => {
      expect(result.current.step).toBe("failed");
    });
    await expectNoContact(client);
  });
});
