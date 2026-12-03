process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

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
});

/**
 * Review cycle 6, finding 1: T070's slot
 * (`profile-incomplete-slot.tsx`) had landed and `job-list-body.tsx`
 * rendered it on the right branch, but `TodayView`'s only call site for
 * `JobList`'s `missingProfileExplanation` prop left it `undefined` — so
 * nothing appeared even in the exact empty + incomplete-profile case
 * the maintainer's FR-031 ruling says is the right one. These tests
 * exercise the real wiring end to end (`TodayView`, not `JobList`
 * directly), so a regression here — the prop going back to `undefined`
 * at that call site — fails them, not just a unit test of the slot in
 * isolation.
 *
 * Witnessed failing before the fix (mutation: removed the
 * `missingProfileExplanation` prop from `today-view.tsx`): all three
 * cases below failed, each on the `screen.getByTestId("missing-profile-
 * notice")` query throwing "Unable to find an element"; restored after,
 * all three passed.
 */
describe("TodayView — WP13's explanation reaches T070's slot (FR-031, review cycle 6)", () => {
  it("renders WP13's notice, with a working link back to step 1, for an incomplete profile and an empty list (en)", async () => {
    renderToday("en");
    await waitFor(() => {
      expect(screen.getByTestId("profile-incomplete-slot")).not.toBeNull();
    });

    const notice = screen.getByTestId("missing-profile-notice");
    expect(notice.textContent).toContain("Finish setting up");

    const link = screen.getByRole("link", { name: "Finish setting up" });
    expect(link.getAttribute("href")).toBe("/en/onboarding");
  });

  it("renders the es translation, not the English fallback", async () => {
    renderToday("es");
    await waitFor(() => {
      expect(screen.getByTestId("missing-profile-notice").textContent).toContain("Termina la configuración");
    });
    expect(screen.getByRole("link", { name: "Terminar la configuración" }).getAttribute("href")).toBe("/es/onboarding");
  });

  it("renders the pt translation, not the English fallback", async () => {
    renderToday("pt");
    await waitFor(() => {
      expect(screen.getByTestId("missing-profile-notice").textContent).toContain("Termine a configuração");
    });
    expect(screen.getByRole("link", { name: "Terminar a configuração" }).getAttribute("href")).toBe("/pt/onboarding");
  });
});
