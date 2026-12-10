process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubViewport } from "@/components/app/list/stub-viewport";
import type { Locale } from "@/i18n/locales";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { TodayView } from "./today-view";

const pushMock = vi.fn();
const replaceMock = vi.fn();

// The admin seed's own fixture reserves `role_family=design&seniority=staff`
// to match zero jobs (job-list.test.tsx uses the same trick) — that, plus
// the admin seed's `hasProfile: false`, is what reaches T070's
// profile-incomplete branch (derive-list-state.ts's precedence rule 5:
// `!hasProfile` only wins once the primary query is already empty).
const EMPTY_AND_INCOMPLETE_SEARCH = "role_family=design&seniority=staff";

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
  useSearchParams: () => new URLSearchParams(EMPTY_AND_INCOMPLETE_SEARCH),
  useRouter: () => ({ push: pushMock, replace: replaceMock }),
  useParams: () => ({ locale: "en" }),
}));

function renderToday(locale: Locale) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <TodayView locale={locale} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  pushMock.mockClear();
  replaceMock.mockClear();
  stubViewport(false);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

/**
 * FR-012: an account without a complete profile never sees Today's list or an error. It is sent to onboarding step 1
 * (the old "Set up your profile" card is replaced by this redirect), in each language.
 */
describe("TodayView — no complete profile (FR-012)", () => {
  it.each(["en", "es", "pt"] as const)(
    "replaces to /%s/onboarding and paints no list, card or error",
    async (locale) => {
      renderToday(locale);
      await waitFor(() => {
        expect(replaceMock).toHaveBeenCalledWith(`/${locale}/onboarding`);
      });
      expect(screen.queryByTestId("profile-incomplete-slot")).toBeNull();
      expect(screen.queryByRole("alert")).toBeNull();
      expect(screen.queryByRole("article")).toBeNull();
    },
  );
});
