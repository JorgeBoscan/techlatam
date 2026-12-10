import { cleanup, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { components } from "@/types/api";

import { OnboardingShell } from "./onboarding-shell";

type Session = components["schemas"]["Session"];

const pushMock = vi.fn();
const replaceMock = vi.fn();
let mockPathname = "/en/onboarding";
let mockSessionData: Session | undefined;
let mockSearch = "";
let mockFetching = false;
let mockProfile: unknown = {
  schema: "profile.v1",
  target_titles: ["Backend Engineer"],
  skills: [{ name: "Go" }],
  languages: [{ code: "es", level: "native" }],
};

vi.mock("next/navigation", () => ({
  usePathname: () => mockPathname,
  useRouter: () => ({ push: pushMock, replace: replaceMock }),
  useSearchParams: () => new URLSearchParams(mockSearch),
}));

vi.mock("@/lib/queries/me", () => ({
  useSession: () => ({ data: mockSessionData, isFetching: mockFetching }),
  useProfile: () => ({ data: mockProfile, isLoading: false, isFetching: false }),
}));

function withOnboarding(
  hasProfile: boolean,
  hasPreferences: boolean,
  source: "form" | "paste" | "mcp" | null = hasProfile ? "form" : null,
): Session {
  return {
    id: "00000000-0000-4000-8000-000000000101",
    email: "ana@example.test",
    role: "user",
    status: "active",
    locale: "en",
    theme: "system",
    onboarding: {
      has_profile: hasProfile,
      has_preferences: hasPreferences,
      profile_source: source,
      profile_complete: hasProfile && hasPreferences,
    },
  };
}

beforeEach(() => {
  pushMock.mockClear();
  replaceMock.mockClear();
  mockPathname = "/en/onboarding";
  mockSessionData = undefined;
  mockSearch = "";
  mockFetching = false;
  mockProfile = {
    schema: "profile.v1",
    target_titles: ["Backend Engineer"],
    skills: [{ name: "Go" }],
    languages: [{ code: "es", level: "native" }],
  };
});

describe("OnboardingShell — the progress indicator (T064, F9)", () => {
  it("announces the current step and the total as real text, not only a visual bar", () => {
    mockSessionData = withOnboarding(false, false);
    render(
      <OnboardingShell locale="en">
        <div>step content</div>
      </OnboardingShell>,
    );
    expect(screen.getByTestId("onboarding-progress-text").textContent).toBe("Step 1 of 3");
  });

  it("is one labelled group: the step's name, the sentence, and three segments that only repeat it", () => {
    mockSessionData = withOnboarding(false, false);
    mockPathname = "/en/onboarding/preferences";
    render(
      <OnboardingShell locale="en">
        <div>step content</div>
      </OnboardingShell>,
    );
    const group = screen.getByRole("group", { name: "Setup progress" });
    expect(group.textContent).toContain("Your preferences");
    expect(group.textContent).toContain("Step 2 of 3");
    // The segments are decoration: hidden from assistive technology, as the design's `aria-hidden` row.
    expect(screen.getByTestId("onboarding-step-profile").parentElement?.getAttribute("aria-hidden")).toBe("true");
  });

  it("draws the steps reached in accent and the steps still to do in the line colour", () => {
    mockSessionData = withOnboarding(false, false);
    mockPathname = "/en/onboarding/preferences";
    render(
      <OnboardingShell locale="en">
        <div>step content</div>
      </OnboardingShell>,
    );
    const states = ["profile", "preferences", "list"].map((step) => {
      const segment = screen.getByTestId(`onboarding-step-${step}`);
      return [segment.getAttribute("data-state"), segment.className.includes("bg-accent")];
    });
    expect(states).toEqual([
      ["done", true],
      ["current", true],
      ["upcoming", false],
    ]);
  });

  it("renders the loading line, not step content, while the session is still resolving", () => {
    mockSessionData = undefined;
    render(
      <OnboardingShell locale="en">
        <div data-testid="step-content">step content</div>
      </OnboardingShell>,
    );
    expect(screen.getByTestId("onboarding-loading")).not.toBeNull();
    expect(screen.queryByTestId("step-content")).toBeNull();
  });

  it("keeps the column at the design's 900 px and draws no extra way out: Skip for now is the steps' own", () => {
    mockSessionData = withOnboarding(false, false);
    const { container } = render(
      <OnboardingShell locale="en">
        <div>step content</div>
      </OnboardingShell>,
    );
    expect(container.querySelector(".max-w-\\[900px\\]")).not.toBeNull();
    expect(screen.queryByTestId("onboarding-leave")).toBeNull();
  });

  it("redirects an unprepared user who requests step 3 directly, derived from the session", () => {
    mockSessionData = withOnboarding(false, false);
    mockPathname = "/en/onboarding/list";
    render(
      <OnboardingShell locale="en">
        <div data-testid="step-content">step content</div>
      </OnboardingShell>,
    );
    expect(replaceMock).toHaveBeenCalledWith("/en/onboarding");
    expect(screen.queryByTestId("step-content")).toBeNull();
  });

  it("resumes at step 2 when a user with a profile but no preferences opens step 1", () => {
    mockSessionData = withOnboarding(true, false);
    mockPathname = "/en/onboarding";
    render(
      <OnboardingShell locale="en">
        <div data-testid="step-content">step content</div>
      </OnboardingShell>,
    );
    expect(replaceMock).toHaveBeenCalledWith("/en/onboarding/preferences");
  });

  it("keeps that user on step 1 when they came back to edit it (the back link's edit marker)", () => {
    mockSessionData = withOnboarding(true, false);
    mockPathname = "/en/onboarding";
    mockSearch = "edit=1";
    render(
      <OnboardingShell locale="en">
        <div data-testid="step-content">step content</div>
      </OnboardingShell>,
    );
    expect(replaceMock).not.toHaveBeenCalled();
    expect(screen.getByTestId("step-content")).not.toBeNull();
  });

  it("does not redirect a user who already completed onboarding away from step 3", () => {
    mockSessionData = withOnboarding(true, true);
    mockPathname = "/en/onboarding/list";
    render(
      <OnboardingShell locale="en">
        <div data-testid="step-content">step content</div>
      </OnboardingShell>,
    );
    expect(replaceMock).not.toHaveBeenCalled();
    expect(screen.getByTestId("step-content")).not.toBeNull();
  });
});

function renderShell(): void {
  render(
    <OnboardingShell locale="en">
      <div data-testid="step-content">step content</div>
    </OnboardingShell>,
  );
}

function segments(): [string | null, boolean][] {
  const group = screen.getByRole("group", { name: "Setup progress" });
  return [...group.querySelectorAll("[data-testid^='onboarding-step-']")].map((el): [string | null, boolean] => [
    el.getAttribute("data-state"),
    el.className.includes("bg-accent"),
  ]);
}

describe("OnboardingShell — one indicator per path, read from the URL and the account (FR-011)", () => {
  it.each([
    ["", "Step 1 of 3", 3],
    ["method=form", "Step 1 of 3", 3],
    ["method=paste", "Step 1 of 2", 2],
    ["method=connect", "Step 1 of 2", 2],
  ])("step 1 with ?%s reads %s with %i segments", (search, text, count) => {
    mockSessionData = withOnboarding(false, false);
    mockSearch = search;
    renderShell();
    expect(screen.getByTestId("onboarding-progress-text").textContent).toBe(text);
    expect(segments()).toHaveLength(count);
    expect(segments()[0]).toEqual(["current", true]);
  });

  it("the list of a paste or connect account is Step 2 of 2, both segments in accent", () => {
    for (const source of ["paste", "mcp"] as const) {
      mockSessionData = withOnboarding(true, true, source);
      mockPathname = "/en/onboarding/list";
      renderShell();
      expect(screen.getAllByTestId("onboarding-progress-text").at(-1)?.textContent).toBe("Step 2 of 2");
      expect(segments()).toEqual([
        ["done", true],
        ["current", true],
      ]);
      cleanup();
    }
  });

  it("the list of a form account is Step 3 of 3, and preferences stays Step 2 of 3 for any account", () => {
    mockSessionData = withOnboarding(true, true, "form");
    mockPathname = "/en/onboarding/list";
    renderShell();
    expect(screen.getByTestId("onboarding-progress-text").textContent).toBe("Step 3 of 3");
    expect(segments()).toHaveLength(3);
    cleanup();
    mockSessionData = withOnboarding(true, true, "paste");
    mockPathname = "/en/onboarding/preferences";
    mockSearch = "edit=1";
    renderShell();
    expect(screen.getByTestId("onboarding-progress-text").textContent).toBe("Step 2 of 3");
  });

  it("resumes at the first step with something missing: an old profile without languages goes back to step 1", () => {
    mockSessionData = withOnboarding(true, false);
    mockProfile = { schema: "profile.v1", target_titles: ["Backend Engineer"], skills: [{ name: "Go" }] };
    mockPathname = "/en/onboarding/list";
    renderShell();
    expect(replaceMock).toHaveBeenCalledWith("/en/onboarding");
  });

  it("sends a complete two-step account that opens step 1 to the list", () => {
    mockSessionData = withOnboarding(true, true, "paste");
    renderShell();
    expect(replaceMock).toHaveBeenCalledWith("/en/onboarding/list");
  });

  it("does not decide while the session is being refetched after a save", () => {
    mockSessionData = withOnboarding(true, false);
    mockPathname = "/en/onboarding/list";
    mockFetching = true;
    renderShell();
    expect(replaceMock).not.toHaveBeenCalled();
    expect(screen.getByTestId("step-content")).not.toBeNull();
  });
});
