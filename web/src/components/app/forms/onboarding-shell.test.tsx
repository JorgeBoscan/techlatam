import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { components } from "@/types/api";

import { OnboardingShell } from "./onboarding-shell";

type Session = components["schemas"]["Session"];

const pushMock = vi.fn();
const replaceMock = vi.fn();
let mockPathname = "/en/onboarding";
let mockSessionData: Session | undefined;

vi.mock("next/navigation", () => ({
  usePathname: () => mockPathname,
  useRouter: () => ({ push: pushMock, replace: replaceMock }),
}));

vi.mock("@/lib/queries/me", () => ({
  useSession: () => ({ data: mockSessionData }),
}));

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
  replaceMock.mockClear();
  mockPathname = "/en/onboarding";
  mockSessionData = undefined;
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

  it("marks exactly the current step with aria-current, identically regardless of viewport markup", () => {
    mockSessionData = withOnboarding(false, false);
    mockPathname = "/en/onboarding/preferences";
    render(
      <OnboardingShell locale="en">
        <div>step content</div>
      </OnboardingShell>,
    );
    expect(screen.getByTestId("onboarding-step-preferences").getAttribute("aria-current")).toBe("step");
    expect(screen.getByTestId("onboarding-step-profile").getAttribute("aria-current")).toBeNull();
    expect(screen.getByTestId("onboarding-step-list").getAttribute("aria-current")).toBeNull();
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

  it("offers a way out to Today that does not depend on completing onboarding", () => {
    mockSessionData = withOnboarding(false, false);
    render(
      <OnboardingShell locale="en">
        <div>step content</div>
      </OnboardingShell>,
    );
    expect(screen.getByTestId("onboarding-leave").getAttribute("href")).toBe("/en/today");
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
