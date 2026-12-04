import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import esDict from "@/locales/es/onboarding.json";
import ptDict from "@/locales/pt/onboarding.json";
import type { components } from "@/types/api";

import { MissingProfileNotice } from "./missing-profile-notice";

type Session = components["schemas"]["Session"];

let mockSessionData: Session | undefined;

const pushMock = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock }),
}));

vi.mock("@/lib/queries/me", () => ({
  useSession: () => ({ data: mockSessionData }),
}));

function session(hasProfile: boolean, hasPreferences: boolean): Session {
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
  mockSessionData = undefined;
  pushMock.mockClear();
});

describe("MissingProfileNotice (T068) — derived from the session, not a local flag", () => {
  it("renders nothing while the session is still loading", () => {
    mockSessionData = undefined;
    const { container } = render(<MissingProfileNotice locale="en" />);
    expect(container.firstChild).toBeNull();
  });

  it("renders nothing once the account has a profile", () => {
    mockSessionData = session(true, false);
    const { container } = render(<MissingProfileNotice locale="en" />);
    expect(container.firstChild).toBeNull();
  });

  it("explains a skipped profile (preferences present, profile missing) with a working link back to step 1", async () => {
    mockSessionData = session(false, true);
    render(<MissingProfileNotice locale="en" />);
    const notice = screen.getByTestId("missing-profile-notice");
    expect(notice.textContent).toContain("Your profile is missing");
    const link = screen.getByRole("link", { name: "Finish my profile" });
    expect(link.getAttribute("href")).toBe("/en/onboarding");

    // Review cycle 4, finding 2: a plain click must go through the
    // intercepting `router.push`, not a full page reload, which is the
    // reason this component exists as a `router.push`-wrapped `<a>`
    // rather than a plain link in the first place.
    const user = userEvent.setup();
    await user.click(link);
    expect(pushMock).toHaveBeenCalledWith("/en/onboarding");
  });

  it("leaves a modifier-click alone, so cmd/ctrl/shift/alt-click still opens step 1 in a new tab instead of navigating the current one (review cycle 4, finding 3)", () => {
    mockSessionData = session(false, true);
    render(<MissingProfileNotice locale="en" />);
    const link = screen.getByRole("link", { name: "Finish my profile" });

    // `user-event`'s `click` takes no modifier options in this version;
    // `fireEvent` sets the synthetic event's `ctrlKey` directly, which
    // is what the handler under test actually reads.
    fireEvent.click(link, { ctrlKey: true });

    expect(pushMock).not.toHaveBeenCalled();
  });

  it("explains an account with neither profile nor preferences, distinctly from the skipped-profile-only message", () => {
    mockSessionData = session(false, false);
    render(<MissingProfileNotice locale="en" />);
    expect(screen.getByTestId("missing-profile-notice").textContent).toContain("Finish setting up");
  });

  it("renders the es translation, not the English fallback", () => {
    mockSessionData = session(false, true);
    render(<MissingProfileNotice locale="es" />);
    expect(screen.getByTestId("missing-profile-notice").textContent).toContain(esDict.missingProfile.titleProfile);
  });

  it("renders the pt translation, not the English fallback", () => {
    mockSessionData = session(false, true);
    render(<MissingProfileNotice locale="pt" />);
    expect(screen.getByTestId("missing-profile-notice").textContent).toContain(ptDict.missingProfile.titleProfile);
  });
});
