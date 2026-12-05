import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render as baseRender, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type * as JobsQueries from "@/lib/queries/jobs";
import type { components } from "@/types/api";

import { OnboardingList } from "./onboarding-list";

type JobsModule = typeof JobsQueries;
type Job = components["schemas"]["Job"];
type Session = components["schemas"]["Session"];

const pushMock = vi.fn();
let mockJobListResult: {
  jobs: Job[];
  isLoading: boolean;
  error: Error | null;
  hasNextPage?: boolean;
  meta?: { total?: number };
};
let mockSessionData: Session | undefined;

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock }),
}));

// Only the list is mocked; the job card's own status hooks stay real (they need the query client below).
vi.mock("@/lib/queries/jobs", async (importOriginal) => ({
  ...(await importOriginal<JobsModule>()),
  useJobList: () => ({ meta: {}, ...mockJobListResult }),
}));

vi.mock("@/lib/queries/me", () => ({
  useSession: () => ({ data: mockSessionData }),
  usePreferences: () => ({ data: { country: "CL" } }),
}));

// The job card carries Save and Discard, which need a query client; the list itself is mocked above.
function render(element: React.ReactElement): ReturnType<typeof baseRender> {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return baseRender(<QueryClientProvider client={client}>{element}</QueryClientProvider>);
}

function job(overrides: Partial<Job> = {}): Job {
  return {
    id: "11111111-1111-4111-8111-111111111111",
    title: "Backend Engineer",
    company: "Acme",
    summary: "Build the thing.",
    source: {
      name: "Greenhouse",
      type: "ats",
      url: "https://boards.greenhouse.io/acme/jobs/1",
      attribution: "via Greenhouse",
      retrieved_at: "2026-11-01T00:00:00.000Z",
    },
    analysis: { score: 82, breakdown: {}, confidence: "high", why: "Matches." },
    ...overrides,
  };
}

function withOnboarding(hasProfile: boolean, hasPreferences: boolean): Session {
  return {
    id: "00000000-0000-4000-8000-000000000101",
    email: "ana@example.test",
    role: "user",
    status: "active",
    locale: "en",
    theme: "system",
    onboarding: { has_profile: hasProfile, has_preferences: hasPreferences },
  };
}

beforeEach(() => {
  pushMock.mockClear();
  mockSessionData = withOnboarding(true, true);
  mockJobListResult = { jobs: [], isLoading: false, error: null };
});

describe("OnboardingList (T067) — the first ranked list and Go to Today", () => {
  it("shows the real loading state while the list is still loading, not an instant list", () => {
    mockJobListResult = { jobs: [], isLoading: true, error: null };
    render(<OnboardingList locale="en" />);
    expect(screen.getByTestId("onboarding-list-loading")).not.toBeNull();
  });

  it("shows the first three jobs through Today's job card, each with its source and its score", () => {
    mockJobListResult = {
      jobs: [1, 2, 3, 4].map((n) =>
        job({ id: `11111111-1111-4111-8111-11111111111${String(n)}`, title: `Role ${String(n)}` }),
      ),
      isLoading: false,
      error: null,
    };
    render(<OnboardingList locale="en" />);
    expect(screen.getAllByRole("article")).toHaveLength(3);
    expect(screen.queryByText("Role 4")).toBeNull();
    // FR-035: the source is disclosed on every card, as the attribution the card draws.
    const tags = screen.getAllByTestId("source-tag");
    expect(tags).toHaveLength(3);
    for (const tag of tags) expect(tag.textContent).toContain("via Greenhouse");
    expect(screen.getAllByRole("img", { name: /82/ })).toHaveLength(3);
  });

  it("opens with the design's title and a lead that names the country in the page's language", () => {
    mockJobListResult = { jobs: [job()], isLoading: false, error: null };
    render(<OnboardingList locale="en" />);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Your first list is ready");
    expect(screen.getByText(/you can apply to from Chile/)).not.toBeNull();
  });

  it("says how many it found, and adds a plus when more pages exist, never a total it cannot back", () => {
    mockJobListResult = {
      jobs: [job(), job({ id: "11111111-1111-4111-8111-111111111112" })],
      isLoading: false,
      error: null,
    };
    const { unmount } = render(<OnboardingList locale="en" />);
    expect(screen.getByText(/We found 2 jobs you can apply to/)).not.toBeNull();
    unmount();
    mockJobListResult = { jobs: [job()], isLoading: false, error: null, hasNextPage: true };
    const second = render(<OnboardingList locale="en" />);
    expect(screen.getByText(/We found 1\+ jobs/)).not.toBeNull();
    second.unmount();
    // The response's total wins over the loaded count (OnboardingList.dc.html "We found [N] jobs").
    mockJobListResult = { jobs: [job()], isLoading: false, error: null, hasNextPage: true, meta: { total: 1234 } };
    render(<OnboardingList locale="en" />);
    expect(screen.getByText(/We found 1,234 jobs/)).not.toBeNull();
  });

  it("offers the assistant card, linking to Connect your AI", () => {
    mockJobListResult = { jobs: [job()], isLoading: false, error: null };
    render(<OnboardingList locale="en" />);
    expect(screen.getByRole("heading", { level: 2, name: "Use it from your AI assistant too" })).not.toBeNull();
    expect(screen.getByRole("link", { name: "Connect your AI" }).getAttribute("href")).toBe("/en/connect");
  });

  it("explains the empty case and offers a route back to preferences, rather than a blank step", async () => {
    const user = userEvent.setup();
    mockJobListResult = { jobs: [], isLoading: false, error: null };
    render(<OnboardingList locale="en" />);

    expect(screen.getByText("No jobs match yet")).not.toBeNull();
    await user.click(screen.getByText("Adjust my preferences"));
    expect(pushMock).toHaveBeenCalledWith("/en/onboarding/preferences");
  });

  it("tells a user who skipped step 1 that the ranking is limited, with a link back to the profile step", () => {
    mockSessionData = withOnboarding(false, true);
    mockJobListResult = { jobs: [job()], isLoading: false, error: null };
    render(<OnboardingList locale="en" />);
    expect(screen.getByTestId("onboarding-limited-notice")).not.toBeNull();
  });

  it("does not show the limited-ranking notice for an account that has a profile", () => {
    mockSessionData = withOnboarding(true, true);
    mockJobListResult = { jobs: [job()], isLoading: false, error: null };
    render(<OnboardingList locale="en" />);
    expect(screen.queryByTestId("onboarding-limited-notice")).toBeNull();
  });

  it("completes onboarding by landing on Today, not by setting a local flag", () => {
    mockJobListResult = { jobs: [job()], isLoading: false, error: null };
    render(<OnboardingList locale="en" />);
    expect(screen.getByTestId("onboarding-go-to-today").getAttribute("href")).toBe("/en/today");
    expect(screen.getByTestId("onboarding-list-back").getAttribute("href")).toBe("/en/onboarding/preferences");
  });

  it("renders job text as text only — an adversarial title is never interpreted as markup", () => {
    mockJobListResult = {
      jobs: [job({ title: "<img src=x onerror=alert(1)>Night Shift Engineer" })],
      isLoading: false,
      error: null,
    };
    render(<OnboardingList locale="en" />);
    expect(document.querySelector("img")).toBeNull();
    expect(screen.getByText("<img src=x onerror=alert(1)>Night Shift Engineer")).not.toBeNull();
  });

  // Review cycle 6's finding 1 fix made step 3 actually render for the
  // first time in e2e, which exposed this: `jobs.ts`'s T028 fixture
  // (`title: "X".repeat(300)`, no whitespace) forced a page-wide
  // horizontal scroll at 360px because the title had no word-break
  // class to fall back on. jsdom does no layout, so this asserts the
  // class that produces the break rather than a pixel width — the real
  // width assertion lives in `onboarding.spec.ts`'s
  // `assertNoHorizontalScroll` (step 3, 12 cases). Review cycle 7's own
  // mutation matrix found `min-w-0` on this same `<span>` equally load-
  // bearing (3359px at 360 with either token alone, 360/360 only with
  // both) — this assertion only checks `break-words`, so removing
  // `min-w-0` alone would still pass here; `assertNoHorizontalScroll` is
  // the only gate that catches that, not this one.
  it("lets an unbreakable, whitespace-free title wrap instead of forcing the page wide", () => {
    mockJobListResult = {
      jobs: [job({ title: "X".repeat(300) })],
      isLoading: false,
      error: null,
    };
    render(<OnboardingList locale="en" />);
    const title = screen.getByText("X".repeat(300));
    expect(title.className).toContain("wrap-anywhere");
  });
});
