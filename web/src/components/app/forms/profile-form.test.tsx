process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { ProfileForm } from "./profile-form";

const pushMock = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock }),
}));

function renderForm() {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <ProfileForm locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  // The "admin" fixture seeds with neither a profile nor preferences
  // (api-mock/fixtures/users.ts) — the blank-account shape onboarding
  // is actually built for; the seeded "user" fixture starts fully
  // onboarded and would make every form here look pre-filled.
  setMockRole("admin");
  pushMock.mockClear();
});

describe("ProfileForm (T065) — the form and the JSON paste must not diverge", () => {
  it("saves an equivalent profile through the form and through the paste route to the same stored document", async () => {
    const user = userEvent.setup();
    const { unmount: unmountForm } = renderForm();

    await user.type(screen.getByLabelText("Target titles"), "Backend Engineer{Enter}");
    await user.type(screen.getByLabelText("Skills"), "Go{Enter}");
    await user.selectOptions(screen.getByLabelText("Seniority"), "senior");
    await user.click(screen.getByTestId("profile-submit"));

    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/preferences");
    });

    const viaForm = await apiClient.request("/v1/me/profile", "get");
    unmountForm();

    resetMockState();
    setMockRole("admin");
    pushMock.mockClear();
    const { unmount: unmountPaste } = renderForm();
    await user.click(screen.getByRole("radio", { name: /paste a profile/i }));
    await user.click(screen.getByLabelText("Your profile as JSON"));
    await user.paste(
      JSON.stringify({
        schema: "profile.v1",
        target_titles: ["Backend Engineer"],
        seniority: "senior",
        skills: [{ name: "Go" }],
      }),
    );
    await user.click(screen.getByTestId("profile-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/preferences");
    });
    const viaPaste = await apiClient.request("/v1/me/profile", "get");
    unmountPaste();

    expect(viaForm).toStrictEqual(viaPaste);
  });

  it("refuses a paste carrying a contact field, with an explanation, rather than silently dropping it", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.click(screen.getByRole("radio", { name: /paste a profile/i }));
    await user.click(screen.getByLabelText("Your profile as JSON"));
    await user.paste(JSON.stringify({ schema: "profile.v1", email: "ana@example.test" }));
    await user.click(screen.getByTestId("profile-submit"));

    const issues = await screen.findByTestId("profile-issues");
    expect(issues.textContent).toContain("email");
    expect(issues.textContent.toLowerCase()).toContain("cannot be part of a profile");
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("shows a translated message for malformed JSON, never a raw parser error or a JSON Pointer", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.click(screen.getByRole("radio", { name: /paste a profile/i }));
    await user.click(screen.getByLabelText("Your profile as JSON"));
    await user.paste("{ not json");
    await user.click(screen.getByTestId("profile-submit"));

    const issues = await screen.findByTestId("profile-issues");
    expect(issues.textContent).toContain(
      "That is not valid JSON. Check for a missing or extra comma, quote or bracket.",
    );
    expect(issues.textContent).not.toMatch(/SyntaxError|JSON\.parse|^\/schema|position \d/);
  });

  // Paired with a positive assertion from the same render (review cycle
  // 1, item 3): a mutation that makes `ProfileForm` render nothing (e.g.
  // `if (locale) return <div />;`) left these two negatives passing
  // while four sibling tests failed, because a blank component
  // trivially has no upload control and no cooldown message either.
  // Asserting that the two real method cards (and the CV notice) are
  // actually present closes that gap — confirmed by hand: with the
  // same mutation applied, this test now fails too (`screen.getByRole`
  // throws).
  it("has no CV upload control — only the form and the paste method cards", () => {
    renderForm();
    expect(screen.getByRole("radio", { name: /fill a short form/i })).not.toBeNull();
    expect(screen.getByRole("radio", { name: /paste a profile/i })).not.toBeNull();
    expect(screen.getByText(/we never ask for a cv file/i)).not.toBeNull();
    expect(screen.queryByText(/upload.*cv/i)).toBeNull();
    expect(document.querySelector('input[type="file"]')).toBeNull();
  });

  // Same pairing as above, against the same mutation: a render-nothing
  // `ProfileForm` would also trivially show no cooldown message, so the
  // negative alone proves nothing. Asserting the submit button and the
  // "skip" control are actually there — confirmed by hand to fail
  // under the same mutation — is what makes this test mean something.
  it("never shows a cooldown message: the first profile is never blocked (PRD F2)", () => {
    renderForm();
    expect(screen.getByTestId("profile-submit")).not.toBeNull();
    expect(screen.getByText(/skip for now/i)).not.toBeNull();
    expect(screen.queryByText(/30.day|cooldown|try again (in|after)/i)).toBeNull();
  });

  it("lets a user skip step 1 without saving anything, advancing straight to preferences", async () => {
    const user = userEvent.setup();
    renderForm();
    await user.click(screen.getByTestId("profile-skip"));
    expect(pushMock).toHaveBeenCalledWith("/en/onboarding/preferences");
  });
});
