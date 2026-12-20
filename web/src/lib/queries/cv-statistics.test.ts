process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { MOCK_CV_STATISTICS_TEXT_VERSION, setMockCvStatisticsScenario } from "@/lib/api-mock/cv-statistics";
import { useConsentHistory } from "@/lib/queries/consents";
import {
  cvStatisticsConsentIsCurrent,
  useCVStatisticsState,
  useGrantCVStatisticsConsent,
  useWithdrawCVStatisticsConsent,
} from "@/lib/queries/cv-statistics";

function render<T>(hook: () => T) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderHook(hook, {
    wrapper: ({ children }: { children: ReactNode }) => createElement(QueryClientProvider, { client }, children),
  });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("cvStatisticsConsentIsCurrent", () => {
  const consent = (granted: boolean, version: string | undefined) => ({
    granted,
    ...(version ? { text_version: version } : {}),
    current_text_version: "v2",
  });

  it("is true only for a grant of the text version in force", () => {
    expect(cvStatisticsConsentIsCurrent(consent(true, "v2"))).toBe(true);
    expect(cvStatisticsConsentIsCurrent(consent(true, "v1"))).toBe(false);
    expect(cvStatisticsConsentIsCurrent(consent(false, undefined))).toBe(false);
    expect(cvStatisticsConsentIsCurrent(consent(false, "v2"))).toBe(false);
  });
});

describe("useCVStatisticsState", () => {
  it("reads a fresh account as not granted, with the current text version", async () => {
    const { result } = render(() => useCVStatisticsState());
    await waitFor(() => {
      expect(result.current.isSuccess).toBe(true);
    });
    expect(result.current.data).toEqual({ granted: false, current_text_version: MOCK_CV_STATISTICS_TEXT_VERSION });
  });
});

describe("consent hooks", () => {
  it("grant then withdraw: the state and the consent history both follow", async () => {
    setMockCvStatisticsScenario("none");
    const { result } = render(() => ({
      state: useCVStatisticsState(),
      history: useConsentHistory(),
      grant: useGrantCVStatisticsConsent(),
      withdraw: useWithdrawCVStatisticsConsent(),
    }));
    await waitFor(() => {
      expect(result.current.state.data?.granted).toBe(false);
    });

    await act(() => result.current.grant.mutateAsync());
    await waitFor(() => {
      expect(result.current.state.data?.granted).toBe(true);
    });
    await waitFor(() => {
      expect(result.current.history.data?.[0]).toMatchObject({ purpose: "cv_statistics", granted: true });
    });

    await act(() => result.current.withdraw.mutateAsync());
    await waitFor(() => {
      expect(result.current.state.data?.granted).toBe(false);
    });
    await waitFor(() => {
      expect(result.current.history.data?.[0]).toMatchObject({ purpose: "cv_statistics", granted: false });
    });
  });
});
