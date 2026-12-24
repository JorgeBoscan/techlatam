process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactElement } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockRole } from "@/lib/api-mock";
import { currentUserState } from "@/lib/api-mock/store";
import { keys } from "@/lib/queries/keys";
import type { components } from "@/types/api";

import { OnboardingShell } from "./onboarding-shell";
import { PreferencesForm } from "./preferences-form";

/**
 * Review cycle 2, finding 1 — the regression guard the reviewer asked
 * for: `PreferencesForm` rendered inside the real `OnboardingShell`,
 * against the real `api-mock` (not a stubbed `useSession`), so the
 * actual race between `useUpdatePreferences`'s session-invalidating
 * `onSuccess` (`src/lib/queries/me.ts`) and the route transition is the
 * thing under test, not a mock of it.
 *
 * `usePathname` is mocked to stay on the preferences step throughout —
 * exactly the condition that exposes the bug: without
 * `announceOnboardingNavigation`, the shell has nothing but that stale
 * pathname to derive `requested` from once the session refetch resolves
 * with both halves done, and `onboardingRedirect`'s rule 1 sends it to
 * Today before the user ever reaches step 3.
 */
const pushMock = vi.fn();
const replaceMock = vi.fn();

// A `let`, not a literal: review cycle 4, finding 1's guard (below) needs
// to move `usePathname`'s answer mid-test, to stand in for a route
// transition actually landing — the cycle 2 guard above never needed
// that, so it never changes this value.
let mockPathname = "/en/onboarding/preferences";

vi.mock("next/navigation", () => ({
  usePathname: () => mockPathname,
  useRouter: () => ({ push: pushMock, replace: replaceMock }),
  useSearchParams: () => new URLSearchParams(),
}));

function shellAroundPreferencesForm(client: QueryClient): ReactElement {
  return (
    <QueryClientProvider client={client}>
      <OnboardingShell locale="en">
        <PreferencesForm locale="en" />
      </OnboardingShell>
    </QueryClientProvider>
  );
}

beforeEach(() => {
  resetMockState();
  setMockRole("admin"); // the admin seed starts blank (T027); see onboarding.spec.ts's header comment.
  // Profile already complete, preferences still missing — the exact
  // precondition the reviewer traced: the account is one preferences
  // submission away from "both halves done", which is what makes
  // `onboardingRedirect`'s rule 1 fire the instant the session refetch
  // lands.
  // The CV half is complete (a title, a skill, a language); the country and a work mode are what step 2 adds, so the
  // account is "finished" (profile_complete) only once the submission below lands (v0-36).
  currentUserState().hasProfile = true;
  currentUserState().profile = {
    schema: "profile.v1",
    target_titles: ["Backend Engineer"],
    skills: [{ name: "Go" }],
    languages: [{ code: "es", level: "native" }],
  } as never;
  mockPathname = "/en/onboarding/preferences";
  pushMock.mockClear();
  replaceMock.mockClear();
});

describe("PreferencesForm inside OnboardingShell (review cycle 2, finding 1) — step 3 must be reachable", () => {
  it("pushes to step 3 and never replaces to Today, even once the session refetch this mutation triggers resolves", async () => {
    const client = new QueryClient();
    render(shellAroundPreferencesForm(client));
    const user = userEvent.setup();

    await user.selectOptions(await screen.findByLabelText("Country you live in"), "CL");
    await user.click(screen.getByRole("checkbox", { name: "Remote" }));
    expect(client.getQueryData<components["schemas"]["Session"]>(keys.me.session())?.onboarding.profile_complete).toBe(
      false,
    );
    await user.click(screen.getByTestId("preferences-submit"));

    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });

    // Wait for the session refetch this mutation triggers to land with both halves done (profile_complete flips from
    // false to true) and settle, then assert the negative: the exact window the shell's redirect rule 1 would fire in.
    await waitFor(() => {
      expect(
        client.getQueryData<components["schemas"]["Session"]>(keys.me.session())?.onboarding.profile_complete,
      ).toBe(true);
      expect(client.isFetching()).toBe(0);
    });
    expect(replaceMock).not.toHaveBeenCalledWith("/en/today");
  });
});

describe("OnboardingShell's announce reset (review cycle 4, finding 1) — a stale announce must not survive a route transition", () => {
  it("clears `announcedStep` once the pathname catches up, so a later back-navigation to a finished step still redirects to Today", async () => {
    const client = new QueryClient();
    const { rerender } = render(shellAroundPreferencesForm(client));
    const user = userEvent.setup();

    await user.selectOptions(await screen.findByLabelText("Country you live in"), "CL");
    await user.click(screen.getByRole("checkbox", { name: "Remote" }));
    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });

    // The route transition lands: the pathname catches up to the step
    // `announceNavigation` announced. This is the reset branch under
    // test (`onboarding-shell.tsx:124-128`) — without it, `announcedStep`
    // stays pinned to "list" for the rest of the component's life.
    mockPathname = "/en/onboarding/list";
    rerender(shellAroundPreferencesForm(client));

    // Walk back to the preferences path (e.g. the browser back button).
    // By now the submission's session refetch has resolved with both
    // halves done. If the reset above did not clear `announcedStep`,
    // `step` stays pinned at "list" forever, `onboardingRedirect`'s rule
    // 1 never sees "preferences" as the requested step, and the replace
    // below never fires.
    mockPathname = "/en/onboarding/preferences";
    rerender(shellAroundPreferencesForm(client));

    await waitFor(() => {
      expect(replaceMock).toHaveBeenCalledWith("/en/today");
    });
  });
});
