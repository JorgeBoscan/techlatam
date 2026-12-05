process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubViewport } from "@/components/app/list/stub-viewport";
import type { Locale } from "@/i18n/locales";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { TodayView } from "./today-view";

const pushMock = vi.fn();

// The admin seed's own fixture reserves `role_family=design&seniority=staff`
// to match zero jobs (job-list.test.tsx uses the same trick) — that, plus
// the admin seed's `hasProfile: false`, is what reaches T070's
// profile-incomplete branch (derive-list-state.ts's precedence rule 5:
// `!hasProfile` only wins once the primary query is already empty).
const EMPTY_AND_INCOMPLETE_SEARCH = "role_family=design&seniority=staff";

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
  useSearchParams: () => new URLSearchParams(EMPTY_AND_INCOMPLETE_SEARCH),
  useRouter: () => ({ push: pushMock }),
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
  stubViewport(false);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

/**
 * TodayEmpty.dc.html "State: no profile yet": an empty list for an account without a profile (FR-031) shows the
 * design's card, with "Set up profile" (onboarding) and "Connect your AI", in each language.
 */
describe("TodayView — the no-profile card (FR-031, TodayEmpty.dc.html)", () => {
  it.each([
    ["en", "Set up your profile to see jobs", "Set up profile", "Connect your AI"],
    ["es", "Configura tu perfil para ver empleos", "Configurar perfil", "Conecta tu IA"],
    ["pt", "Configure seu perfil para ver vagas", "Configurar perfil", "Conecte sua IA"],
  ] as const)("renders the card, its two buttons and their links (%s)", async (locale, title, setUp, connect) => {
    renderToday(locale);
    await waitFor(() => {
      expect(screen.getByTestId("profile-incomplete-slot")).not.toBeNull();
    });

    expect(screen.getByRole("heading", { name: title, level: 2 })).not.toBeNull();
    expect(screen.getByRole("link", { name: setUp }).getAttribute("href")).toBe(`/${locale}/onboarding`);
    expect(screen.getByRole("link", { name: connect }).getAttribute("href")).toBe(`/${locale}/connect`);
  });
});
