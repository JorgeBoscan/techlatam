process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";

import { ProfileForm } from "./profile-form";

const pushMock = vi.fn();
const replaceMock = vi.fn();
let search = "";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock, replace: replaceMock }),
  usePathname: () => "/en/onboarding",
  useSearchParams: () => new URLSearchParams(search),
}));

function renderForm() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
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
  replaceMock.mockClear();
  search = "";
});

/** What step 1's short form needs besides a title: a skill and a language, picked from the list. */
async function fillRequired(user: ReturnType<typeof userEvent.setup>): Promise<void> {
  await user.type(screen.getByLabelText("Target titles"), "Backend Engineer{Enter}");
  await user.type(screen.getByLabelText("Skills"), "Go{Enter}");
  await user.type(screen.getByRole("combobox", { name: "Languages" }), "español - nativo{Enter}");
}

describe("ProfileForm (T065) save failure", () => {
  it("shows an alert when the save fails, and does not move on", async () => {
    const user = userEvent.setup();
    renderForm();
    setMockRouteFailure("PUT /v1/me/profile", { status: 500, code: "internal" });

    await fillRequired(user);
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

    await fillRequired(user);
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

    await fillRequired(user);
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
        languages: [{ code: "es", level: "native" }],
        location: { country: "CL" },
        work_modes: ["remote"],
      }),
    );
    await user.click(screen.getByTestId("profile-submit"));
    // A complete paste leaves nothing for step 2, so it goes straight to the list.
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
    const viaPaste = await apiClient.request("/v1/me/profile", "get");
    unmountPaste();

    // The CV half is the same through both routes; the paste also carried the preferences step 2 would collect.
    const cv = (doc: object): object =>
      Object.fromEntries(Object.entries(doc).filter(([key]) => key !== "location" && key !== "work_modes"));
    expect(cv(viaForm)).toEqual(cv(viaPaste));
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
  it("draws the design's four method cards; the CV upload is enabled and reads nothing until a file is chosen", () => {
    renderForm();
    expect(screen.getByRole("radio", { name: "Short form" })).not.toBeNull();
    expect(screen.getByRole("radio", { name: "Paste a profile" })).not.toBeNull();
    expect(screen.getByRole("radio", { name: "Connect your AI" })).not.toBeNull();
    const upload = screen.getByRole("radio", { name: "Upload CV" });
    expect((upload as HTMLInputElement).disabled).toBe(false);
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
    expect(screen.getByTestId("connect-panel")).not.toBeNull();
    // SC-001: no link to the Connect page anywhere on the panel.
    expect(document.querySelector('a[href$="/connect"]')).toBeNull();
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
    expect(screen.queryByText(/30.day|cooldown|try again (in|after)/i)).toBeNull();
  });

  it("has no Skip for now on step 1 (v0-36 D5): Continue is the only way on", () => {
    renderForm();
    expect(screen.getByTestId("profile-submit")).not.toBeNull();
    expect(screen.queryByTestId("profile-skip")).toBeNull();
    expect(screen.queryByText(/skip for now/i)).toBeNull();
  });
});

describe("ProfileForm: the chosen method lives in the URL (v0-36)", () => {
  it("writes ?method= with replace, never push, so the history gets no extra entry", async () => {
    const user = userEvent.setup();
    renderForm();
    await user.click(screen.getByRole("radio", { name: "Paste a profile" }));
    expect(replaceMock).toHaveBeenLastCalledWith("/en/onboarding?method=paste");
    await user.click(screen.getByRole("radio", { name: "Connect your AI" }));
    expect(replaceMock).toHaveBeenLastCalledWith("/en/onboarding?method=connect");
    await user.click(screen.getByRole("radio", { name: "Short form" }));
    expect(replaceMock).toHaveBeenLastCalledWith("/en/onboarding?method=form");
    expect(pushMock).not.toHaveBeenCalled();
  });

  it.each([
    ["connect", "Connect your AI"],
    ["paste", "Paste a profile"],
    ["form", "Short form"],
    ["bogus", "Short form"],
    ["upload", "Upload CV"],
  ])("opens on the method ?method=%s names: %s", (value, card) => {
    search = `edit=1&method=${value}`;
    renderForm();
    expect(screen.getByRole<HTMLInputElement>("radio", { name: card }).checked).toBe(true);
  });
});

describe("ProfileForm: step 1's required fields (v0-36, FR-018)", () => {
  it("opens clean, then names every empty required field after Continue, focuses the first and saves nothing", async () => {
    const user = userEvent.setup();
    renderForm();
    expect(screen.queryByRole("alert")).toBeNull();

    await user.click(screen.getByTestId("profile-submit"));

    expect((await screen.findByText("Add at least one target title.")).getAttribute("role")).toBe("alert");
    expect(screen.getByText("Add at least one skill.").getAttribute("role")).toBe("alert");
    expect(screen.getByText("Add at least one language, with your level.").getAttribute("role")).toBe("alert");
    expect(screen.getByLabelText("Target titles").getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByLabelText("Skills").getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByRole("combobox", { name: "Languages" }).getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(screen.getByLabelText("Target titles"));
    expect(pushMock).not.toHaveBeenCalled();
    await expect(apiClient.request("/v1/me/profile", "get")).rejects.toMatchObject({ status: 404 });

    // Each error clears as its field gets a value, and the first one still empty takes the focus.
    await user.type(screen.getByLabelText("Target titles"), "Backend Engineer{Enter}");
    expect(screen.queryByText("Add at least one target title.")).toBeNull();
    await user.click(screen.getByTestId("profile-submit"));
    expect(document.activeElement).toBe(screen.getByLabelText("Skills"));

    await user.type(screen.getByLabelText("Skills"), "Go{Enter}");
    await user.type(screen.getByRole("combobox", { name: "Languages" }), "español - nativo{Enter}");
    await user.click(screen.getByTestId("profile-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/preferences");
    });
  });

  it("saves with source=form explicitly", async () => {
    const user = userEvent.setup();
    renderForm();
    const real = apiClient.request.bind(apiClient);
    const spy = vi.spyOn(apiClient, "request");
    spy.mockImplementation((...args: Parameters<typeof real>) => real(...args));
    await fillRequired(user);
    await user.click(screen.getByTestId("profile-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/preferences");
    });
    const put = spy.mock.calls.find(([path, method]) => path === "/v1/me/profile" && method === "put");
    expect(put?.[2]).toMatchObject({ params: { query: { source: "form" } } });
    expect((await apiClient.request("/v1/me", "get")).onboarding.profile_source).toBe("form");
    spy.mockRestore();
  });
});

describe("ProfileForm: the paste is checked after the overlay (v0-36, FR-018)", () => {
  const CV_ONLY = JSON.stringify({
    schema: "profile.v1",
    target_titles: ["Data Engineer"],
    skills: [{ name: "SQL" }],
    languages: [{ code: "en", level: "C1" }],
  });

  async function pasteCvOnly(user: ReturnType<typeof userEvent.setup>) {
    await user.click(screen.getByRole("radio", { name: "Paste a profile" }));
    await user.click(screen.getByLabelText("Your profile as JSON"));
    await user.paste(CV_ONLY);
    await user.click(screen.getByTestId("profile-submit"));
  }

  it("refuses a CV-only paste on an empty account, naming the missing fields, and saves nothing", async () => {
    const user = userEvent.setup();
    renderForm();
    await waitFor(() => {
      expect(screen.getByTestId("profile-submit")).not.toBeNull();
    });
    await pasteCvOnly(user);

    const issues = await screen.findByTestId("profile-issues");
    expect(issues.getAttribute("role")).toBe("alert");
    expect(issues.textContent).toContain("location.country");
    expect(issues.textContent).toContain("work_modes");
    expect(issues.textContent).not.toContain("Data Engineer");
    expect(pushMock).not.toHaveBeenCalled();
    await expect(apiClient.request("/v1/me/profile", "get")).rejects.toMatchObject({ status: 404 });
  });

  it("accepts a CV-only paste when the account already holds its preferences, saves it as paste and goes to the list", async () => {
    setMockRole("user");
    const user = userEvent.setup();
    renderForm();
    // The overlay needs the stored profile; wait for the form to hold what the account has.
    await waitFor(() => {
      expect(screen.getByLabelText("Target titles")).not.toBeNull();
    });
    await pasteCvOnly(user);

    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
    expect((await apiClient.request("/v1/me", "get")).onboarding).toMatchObject({
      profile_source: "paste",
      profile_complete: true,
    });
    expect((await apiClient.request("/v1/me/profile", "get")).target_titles).toEqual(["Data Engineer"]);
  });
});

describe("ProfileForm seniority select (v0-37)", () => {
  it("offers the seven taxonomy levels in order, with their labels", () => {
    renderForm();
    const select = screen.getByLabelText<HTMLSelectElement>("Seniority");
    expect([...select.options].map((o) => o.value)).toEqual([
      "",
      "intern",
      "junior",
      "mid",
      "senior",
      "staff",
      "principal",
      "lead",
    ]);
    expect([...select.options].map((o) => o.textContent)[1]).toBe("Intern");
    expect([...select.options].map((o) => o.textContent)[7]).toBe("Lead");
  });
});
