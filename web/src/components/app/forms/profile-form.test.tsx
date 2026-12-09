process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";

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

describe("ProfileForm (T065) save failure", () => {
  it("shows an alert when the save fails, and does not move on", async () => {
    const user = userEvent.setup();
    renderForm();
    setMockRouteFailure("PUT /v1/me/profile", { status: 500, code: "internal" });

    await user.type(screen.getByLabelText("Target titles"), "Backend Engineer{Enter}");
    await user.click(screen.getByTestId("profile-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("We could not save your profile. Please try again.");
    expect(pushMock).not.toHaveBeenCalled();
  });
});

describe("ProfileForm — a 422 invalid_profile names the refused fields (v0-27)", () => {
  it.each([
    ["/languages/0/level", "languages[0].level"],
    ["/", "the profile as a whole"],
  ])("shows %s as %s instead of the generic error", async (pointer, shown) => {
    const user = userEvent.setup();
    renderForm();
    const body = { error: { code: "invalid_profile", message: "x", fields: [pointer] } };
    const real = apiClient.request.bind(apiClient);
    const spy = vi
      .spyOn(apiClient, "request")
      .mockImplementation(((path: string, method: string, ...rest: unknown[]) =>
        method === "put"
          ? Promise.reject(new ApiError(422, "invalid_profile", "x", body))
          : (real as (...a: unknown[]) => unknown)(path, method, ...rest)) as typeof apiClient.request);

    await user.type(screen.getByLabelText("Target titles"), "Backend Engineer{Enter}");
    await user.click(screen.getByTestId("profile-submit"));

    const alert = await screen.findByTestId("profile-issues");
    expect(alert.textContent).toContain(shown);
    expect(alert.textContent).not.toContain("We could not save your profile");
    spy.mockRestore();
  });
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

  it("shows the prompt box with the paste method only (v0-29)", async () => {
    const user = userEvent.setup();
    renderForm();
    expect(screen.queryByTestId("prompt-box")).toBeNull();
    await user.click(screen.getByRole("radio", { name: /paste a profile/i }));
    expect(screen.getByTestId("prompt-box")).not.toBeNull();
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
  it("draws the design's four method cards; the CV upload is disabled and reads nothing", () => {
    renderForm();
    expect(screen.getByRole("radio", { name: "Short form" })).not.toBeNull();
    expect(screen.getByRole("radio", { name: "Paste a profile" })).not.toBeNull();
    expect(screen.getByRole("radio", { name: "Connect your AI" })).not.toBeNull();
    const upload = screen.getByRole("radio", { name: "Upload CV" });
    expect((upload as HTMLInputElement).disabled).toBe(true);
    expect(document.querySelector('input[type="file"]')).toBeNull();
  });

  it("selecting a method moves the choice and swaps the card below it", async () => {
    const user = userEvent.setup();
    renderForm();
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Short form" }).checked).toBe(true);
    expect(screen.getByLabelText("Target titles")).not.toBeNull();

    await user.click(screen.getByRole("radio", { name: "Connect your AI" }));
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Connect your AI" }).checked).toBe(true);
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Short form" }).checked).toBe(false);
    expect(screen.queryByLabelText("Target titles")).toBeNull();
    expect(screen.getByTestId("profile-connect-link").getAttribute("href")).toBe("/en/connect");
  });

  it("keeps the whole card as the tap target: the card is the radio's label", async () => {
    const user = userEvent.setup();
    renderForm();
    await user.click(screen.getByText("Paste a profile"));
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Paste a profile" }).checked).toBe(true);
  });

  it("shows only the selected method's description, in one live line under the cards", async () => {
    const user = userEvent.setup();
    renderForm();
    expect(screen.queryByText("Ask any AI to turn your CV into a profile with our prompt, then paste it.")).toBeNull();
    await user.click(screen.getByText("Paste a profile"));
    const detail = screen.getByText("Ask any AI to turn your CV into a profile with our prompt, then paste it.", {
      exact: false,
    });
    expect(detail.getAttribute("aria-live")).toBe("polite");
    expect(detail.textContent).toBe(
      "Paste a profile: Ask any AI to turn your CV into a profile with our prompt, then paste it.",
    );
  });

  it("adds a language only by picking it from the list, and a new level replaces the old tag", async () => {
    const user = userEvent.setup();
    renderForm();
    const languages = screen.getByRole("combobox", { name: "Languages" });

    // "eng" lists every English level, native first; the arrow keys move the highlight and Enter picks it.
    await user.type(languages, "eng");
    const options = screen.getAllByRole("option");
    expect(options.map((o) => o.textContent)).toContain("English (C1)");
    expect(languages.getAttribute("aria-expanded")).toBe("true");
    await user.keyboard("{ArrowDown}{ArrowDown}{Enter}");
    expect(screen.getByRole("button", { name: /English \(C1\)/ })).not.toBeNull();

    // An exact spelling with any separator narrows to one option, which Enter picks.
    await user.type(languages, "español - nativo{Enter}");
    expect(screen.getByRole("button", { name: /Spanish \(native\)/ })).not.toBeNull();

    // A click picks too; English at B2 replaces English at C1.
    await user.type(languages, "english b2");
    await user.click(screen.getByRole("option", { name: "English (B2)" }));
    expect(screen.getByRole("button", { name: /English \(B2\)/ })).not.toBeNull();
    expect(screen.queryByRole("button", { name: /English \(C1\)/ })).toBeNull();

    // Text that matches no option never becomes a tag.
    await user.type(languages, "Klingon (native){Enter}");
    expect(screen.getByText("Pick a language from the list")).not.toBeNull();
    expect(screen.queryByRole("button", { name: /Klingon/ })).toBeNull();

    // Escape closes the list.
    await user.clear(languages);
    await user.type(languages, "por{Escape}");
    expect(languages.getAttribute("aria-expanded")).toBe("false");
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

  it("lets a user skip step 1 without saving anything: Skip for now is a link to Today", async () => {
    const user = userEvent.setup();
    renderForm();
    const skip = screen.getByTestId("profile-skip");
    expect(skip.tagName).toBe("A");
    expect(skip.getAttribute("href")).toBe("/en/today");
    await user.type(screen.getByLabelText("Target titles"), "Backend Engineer{Enter}");
    expect(pushMock).not.toHaveBeenCalled();
    // Nothing saved: the profile read is a 404, as the real API answers.
    await expect(apiClient.request("/v1/me/profile", "get")).rejects.toMatchObject({ status: 404 });
  });
});
