process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { MOCK_TAILOR_TEXT_VERSION, setMockTailorScenario, type TailorScenario } from "@/lib/api-mock/tailor";
import { useConsentHistory } from "@/lib/queries/consents";
import {
  tailoringConsentIsCurrent,
  useGrantTailoringConsent,
  useTailor,
  useTailoringState,
  useWithdrawTailoringConsent,
} from "@/lib/queries/tailor";

const JOB = "00000000-0000-4000-8000-000000000001";

function render<T>(hook: () => T) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderHook(hook, {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
}

function scenario(name: TailorScenario): void {
  setMockTailorScenario(name);
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("tailoringConsentIsCurrent", () => {
  const state = (granted: boolean, version: string | undefined) => ({
    consent: { granted, ...(version ? { text_version: version } : {}), current_text_version: "v2" },
    allowance: { used: 0, limit: 3, resets_at: "2027-01-01T00:00:00Z" },
    has_cv_content: true,
  });

  it("needs consent to the text version in force", () => {
    expect(tailoringConsentIsCurrent(state(true, "v2"))).toBe(true);
    expect(tailoringConsentIsCurrent(state(true, "v1"))).toBe(false);
    expect(tailoringConsentIsCurrent(state(false, undefined))).toBe(false);
  });
});

describe("useTailoringState", () => {
  it("reads consent, allowance and the stored-CV flag", async () => {
    scenario("ok");
    const { result } = render(() => useTailoringState());
    await waitFor(() => {
      expect(result.current.isSuccess).toBe(true);
    });
    expect(result.current.data?.consent.text_version).toBe(MOCK_TAILOR_TEXT_VERSION);
    expect(result.current.data?.allowance).toMatchObject({ used: 0, limit: 3 });
    expect(result.current.data?.has_cv_content).toBe(true);
  });
});

describe("consent hooks", () => {
  it("grant then withdraw: the state and the consent history both follow", async () => {
    scenario("no_consent");
    const { result } = render(() => ({
      state: useTailoringState(),
      history: useConsentHistory(),
      grant: useGrantTailoringConsent(),
      withdraw: useWithdrawTailoringConsent(),
    }));
    await waitFor(() => {
      expect(result.current.state.data?.consent.granted).toBe(false);
    });

    await act(() => result.current.grant.mutateAsync());
    await waitFor(() => {
      expect(result.current.state.data?.consent.granted).toBe(true);
    });
    await waitFor(() => {
      expect(result.current.history.data?.[0]).toMatchObject({ purpose: "tailoring", granted: true });
    });

    await act(() => result.current.withdraw.mutateAsync());
    await waitFor(() => {
      expect(result.current.state.data?.consent.granted).toBe(false);
    });
    await waitFor(() => {
      expect(result.current.history.data?.[0]).toMatchObject({ purpose: "tailoring", granted: false });
    });
  });
});

describe("useTailor", () => {
  it("returns the tailored content and counts the use", async () => {
    scenario("ok");
    const { result } = render(() => ({ state: useTailoringState(), tailor: useTailor(JOB) }));
    await act(async () => {
      await result.current.tailor.mutateAsync();
    });
    await waitFor(() => {
      expect(result.current.tailor.data?.changes.length).toBeGreaterThan(0);
    });
    await waitFor(() => {
      expect(result.current.state.data?.allowance.used).toBe(1);
    });
  });

  it.each([
    ["no_consent", "no_consent"],
    ["used", "used"],
    ["budget", "budget"],
    ["paused", "paused"],
    ["no_cv", "no_cv_content"],
    ["error", "unavailable"],
  ] as const)("a %s refusal carries the server's reason %s", async (name, reason) => {
    scenario(name);
    const { result } = render(() => useTailor(JOB));
    await act(async () => {
      await result.current.mutateAsync().catch(() => undefined);
    });
    await waitFor(() => {
      expect(result.current.error).toMatchObject({ code: reason });
    });
  });
});
