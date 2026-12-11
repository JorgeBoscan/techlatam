process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { COUNTRY_OPTIONS } from "@/components/app/forms/onboarding-options";
import { apiClient, ApiError } from "@/lib/api-client";
import {
  clearMockRouteFailure,
  resetMockState,
  setMockLatencyMs,
  setMockRole,
  setMockRouteFailure,
} from "@/lib/api-mock";
import { USER_PROFILE } from "@/lib/api-mock/fixtures/users";

import { clearProfileDraft } from "./profile-form-state";
import { ProfileView } from "./profile-view";

function renderProfile() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <ProfileView locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  window.localStorage.clear();
  window.sessionStorage.clear();
});

const CV_ONLY = {
  schema: "profile.v1",
  target_titles: ["Data Engineer"],
  seniority: "staff",
  skills: [{ name: "SQL" }],
  languages: [{ code: "en", level: "C1" }],
};

describe("ProfileView (T093)", () => {
  it("shows what is already stored before any editing happens", async () => {
    renderProfile();
    const firstTitle = USER_PROFILE.target_titles?.[0];
    if (!firstTitle) throw new Error("fixture has no target title to assert against");
    expect(await screen.findByText(firstTitle)).toBeTruthy();
  });

  // v0-37 (FR-010): an assistant stored the values in another case; the selects still show them as chosen.
  it("shows a stored 'Senior' and period 'Month' as selected, whatever their case or spacing", async () => {
    await apiClient.request("/v1/me/profile", "put", {
      body: {
        ...USER_PROFILE,
        seniority: " Senior ",
        min_salary: { amount: 3000, currency: "USD", period: "Month", basis: "gross" },
      },
    });
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const seniority = screen.getByLabelText<HTMLSelectElement>("Seniority");
    expect(seniority.selectedOptions[0]?.textContent).toBe("Senior");
    const period = screen.getByLabelText<HTMLSelectElement>("Period");
    expect(period.value).toBe("month");
  });

  it("shows a stored 'Lead / Staff' as Lead / Staff and period 'Mensal' as month", async () => {
    await apiClient.request("/v1/me/profile", "put", {
      body: {
        ...USER_PROFILE,
        seniority: "Lead / Staff",
        min_salary: { amount: 3000, currency: "USD", period: "Mensal", basis: "gross" },
      },
    });
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const seniority = screen.getByLabelText<HTMLSelectElement>("Seniority");
    expect(seniority.value).toBe("staff");
    expect(seniority.selectedOptions[0]?.textContent).toBe("Lead / Staff");
    expect(screen.getByLabelText<HTMLSelectElement>("Period").value).toBe("month");
  });

  // v0-37 (Q1): all seven taxonomy levels, in taxonomy order, in the Profile page's select.
  it("offers every taxonomy seniority level in order", async () => {
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const seniority = screen.getByLabelText<HTMLSelectElement>("Seniority");
    expect([...seniority.options].map((o) => o.value)).toEqual([
      "",
      "intern",
      "junior",
      "mid",
      "senior",
      "staff",
      "principal",
      "lead",
    ]);
    expect([...seniority.options].map((o) => o.textContent).slice(1)).toEqual([
      "Intern",
      "Junior",
      "Mid",
      "Senior",
      "Lead / Staff",
      "Principal",
      "Lead",
    ]);
  });

  // v0-37 (Q3): a stored currency the select does not list stays selected and is saved unchanged.
  it("keeps a stored currency the list does not offer, selected and saved", async () => {
    const user = userEvent.setup();
    await apiClient.request("/v1/me/profile", "put", {
      body: { ...USER_PROFILE, min_salary: { amount: 3000, currency: "EUR", period: "month", basis: "gross" } },
    });
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const currency = screen.getByLabelText<HTMLSelectElement>("Currency");
    expect(currency.value).toBe("EUR");
    expect([...currency.options].map((o) => o.value)).toContain("USD");

    await user.click(screen.getByRole("button", { name: /save profile/i }));
    await screen.findByText(/^saved\.$/i);
    const stored = await apiClient.request("/v1/me/profile", "get");
    expect(stored.min_salary?.currency).toBe("EUR");
  });

  it("persists an edit and shows it without a reload", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });

    const yearsInput = screen.getByLabelText(/years of experience/i);
    await user.clear(yearsInput);
    await user.type(yearsInput, "9");
    await user.click(screen.getByRole("button", { name: /save profile/i }));

    await screen.findByText(/^saved\.$/i);
    expect((yearsInput as HTMLInputElement).value).toBe("9");
  });

  it("saves the employment types and the exclusions in both stored documents", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });

    await user.click(screen.getByRole("checkbox", { name: "Contractor" }));
    await user.click(screen.getByRole("checkbox", { name: "Employee" }));
    await user.type(screen.getByLabelText("Exclude jobs mentioning (optional)"), "crypto{Enter}");
    await user.click(screen.getByRole("button", { name: /save profile/i }));
    await screen.findByText(/^saved\.$/i);

    const profile = await apiClient.request("/v1/me/profile", "get");
    expect(profile.employment_types).toEqual(["contractor"]);
    expect(profile.exclude_keywords).toEqual(["sales", "crypto"]);
    const preferences = await apiClient.request("/v1/me/preferences", "get");
    expect(preferences.excluded_keywords).toEqual(["sales", "crypto"]);
  });

  it("shows an alert when the save fails, keeps the edits, and says nothing was saved", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    setMockRouteFailure("PUT /v1/me/profile", { status: 500, code: "internal" });

    const years = screen.getByLabelText(/years of experience/i);
    await user.clear(years);
    await user.type(years, "9");
    await user.click(screen.getByRole("button", { name: /save profile/i }));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("We couldn’t save your changes. Your edits are still here — try again.");
    expect(screen.queryByText(/^saved\.$/i)).toBeNull();
    expect((years as HTMLInputElement).value).toBe("9");
  });

  it("names the refused field when the server answers 422 invalid_profile (v0-29), as onboarding does", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const real = apiClient.request.bind(apiClient);
    const body = { error: { code: "invalid_profile", message: "x", fields: ["/languages/0/level"] } };
    const spy = vi
      .spyOn(apiClient, "request")
      .mockImplementation(((path: string, method: string, ...rest: unknown[]) =>
        method === "put" && path === "/v1/me/profile"
          ? Promise.reject(new ApiError(422, "invalid_profile", "x", body))
          : (real as (...a: unknown[]) => unknown)(path, method, ...rest)) as typeof apiClient.request);

    await user.click(screen.getByRole("button", { name: /save profile/i }));

    const issues = await screen.findByTestId("profile-issues");
    expect(issues.textContent).toContain("languages[0].level");
    expect(screen.queryByText(/Your edits are still here/)).toBeNull();
    spy.mockRestore();
  });

  it("names the required field an edit emptied when the server answers 422 (v0-36, FR-020)", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const real = apiClient.request.bind(apiClient);
    const body = { error: { code: "invalid_profile", message: "x", fields: ["/skills"] } };
    // The server's rule: a complete profile is never saved incomplete, and the 422 names what is missing.
    const spy = vi
      .spyOn(apiClient, "request")
      .mockImplementation(((path: string, method: string, ...rest: unknown[]) =>
        method === "put" && path === "/v1/me/profile"
          ? Promise.reject(new ApiError(422, "invalid_profile", "x", body))
          : (real as (...a: unknown[]) => unknown)(path, method, ...rest)) as typeof apiClient.request);

    for (const row of screen.getAllByTestId("profile-skill-row")) {
      await user.click(within(row).getByRole("button", { name: /^Remove / }));
    }
    await user.click(screen.getByRole("button", { name: /save profile/i }));

    const issues = await screen.findByTestId("profile-issues");
    expect(issues.getAttribute("role")).toBe("alert");
    expect(issues.textContent).toContain("skills");
    expect(screen.queryByText(/^saved\.$/i)).toBeNull();
    spy.mockRestore();
  });

  // The draft is the user's unsaved profile: it lives in this tab only and never in localStorage.
  describe("the unsaved draft", () => {
    async function editYears(user: ReturnType<typeof userEvent.setup>): Promise<HTMLInputElement> {
      await screen.findByRole("button", { name: /save profile/i });
      const years = screen.getByLabelText<HTMLInputElement>(/years of experience/i);
      await user.clear(years);
      await user.type(years, "7");
      return years;
    }

    it("is kept in sessionStorage and never in localStorage", async () => {
      const user = userEvent.setup();
      renderProfile();
      await editYears(user);

      expect(window.localStorage.getItem("tl.profileDraft")).toBeNull();
      expect(JSON.parse(window.sessionStorage.getItem("tl.profileDraft") ?? "null")).toMatchObject({
        yearsExperience: 7,
      });
    });

    it("is offered again when the page is opened again in the same tab", async () => {
      const user = userEvent.setup();
      const first = renderProfile();
      await editYears(user);
      first.unmount();

      renderProfile();
      expect(await screen.findByText("Showing your unsaved changes from last time.")).not.toBeNull();
      expect(screen.getByLabelText<HTMLInputElement>(/years of experience/i).value).toBe("7");
    });

    it("removes an old draft from localStorage on load, and does not use it", async () => {
      window.localStorage.setItem("tl.profileDraft", JSON.stringify({ targetTitles: ["Left behind"] }));
      renderProfile();
      await screen.findByRole("button", { name: /save profile/i });

      expect(window.localStorage.getItem("tl.profileDraft")).toBeNull();
      expect(screen.queryByText("Left behind")).toBeNull();
      expect(screen.queryByText("Showing your unsaved changes from last time.")).toBeNull();
    });

    it("is emptied by clearProfileDraft()", async () => {
      const user = userEvent.setup();
      renderProfile();
      await editYears(user);
      expect(window.sessionStorage.getItem("tl.profileDraft")).not.toBeNull();

      clearProfileDraft();

      expect(window.sessionStorage.getItem("tl.profileDraft")).toBeNull();
      expect(window.localStorage.getItem("tl.profileDraft")).toBeNull();
    });
  });

  it("keeps the status banner as a live region and fills it, in the design's accent frame, when the profile is saved", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const banner = screen.getByTestId("profile-status");
    expect(banner.getAttribute("role")).toBe("status");
    expect(banner.textContent).toBe("");

    await user.click(screen.getByRole("button", { name: /save profile/i }));
    await screen.findByText(/^saved\.$/i);
    expect(banner.className).toContain("border-accent");
    expect(banner.className).toContain("rounded-[10px]");
  });

  // v0-31 (maintainer): Profile takes onboarding step 1's method tabs, the same component, with one card below.
  it("offers onboarding's method tabs: Short form first, Upload CV linking to the AI run, one card for the chosen method", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });

    const tab = (name: string): HTMLInputElement => screen.getByRole<HTMLInputElement>("radio", { name });
    expect(tab("Short form").checked).toBe(true);
    expect(tab("Upload CV").disabled).toBe(false);
    expect(screen.queryByText("Coming soon")).toBeNull();
    expect(screen.getByRole("heading", { name: "Your profile" })).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Edit below" })).toBeNull();

    await user.click(tab("Paste a profile"));
    expect(screen.getByTestId("prompt-box")).not.toBeNull();
    expect(screen.getByLabelText("Your profile as JSON")).not.toBeNull();
    expect(screen.queryByLabelText("Target titles")).toBeNull();

    await user.click(tab("Upload CV"));
    expect(screen.getByTestId("profile-upload-link").getAttribute("href")).toMatch(/\/ai-run$/);
    expect(screen.queryByLabelText("Your profile as JSON")).toBeNull();

    await user.click(tab("Connect your AI"));
    // The v0-31 link card, not onboarding's inline panel (FR-001: that is step 1 only).
    expect(screen.getByTestId("profile-connect-link").getAttribute("href")).toMatch(/\/connect$/);
    expect(screen.queryByTestId("connect-panel")).toBeNull();
    expect(screen.queryByTestId("prompt-box")).toBeNull();
  });

  it("loads a pasted profile into the form without saving it", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    await user.click(screen.getByRole("radio", { name: "Paste a profile" }));
    await user.click(screen.getByLabelText("Your profile as JSON"));
    await user.paste(JSON.stringify(CV_ONLY));
    await user.click(screen.getByRole("button", { name: "Use this profile" }));

    // Back on the short form, with the pasted titles loaded and nothing saved yet. The preferences the paste left
    // out are the stored ones (the overlay), so the country is still there.
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Short form" }).checked).toBe(true);
    expect(screen.getByText("Data Engineer")).not.toBeNull();
    expect(screen.getByLabelText<HTMLSelectElement>("Country you live in").value).not.toBe("");
    expect(screen.queryByLabelText("Your profile as JSON")).toBeNull();
    const stored = await apiClient.request("/v1/me/profile", "get");
    expect(stored.target_titles).not.toContain("Data Engineer");
  });

  it("refuses a CV-only paste on an empty account, naming the missing fields, and loads nothing (v0-36)", async () => {
    setMockRole("admin");
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    await user.click(screen.getByRole("radio", { name: "Paste a profile" }));
    await user.click(screen.getByLabelText("Your profile as JSON"));
    await user.paste(JSON.stringify(CV_ONLY));
    await user.click(screen.getByRole("button", { name: "Use this profile" }));

    const issues = await screen.findByTestId("profile-issues");
    expect(issues.getAttribute("role")).toBe("alert");
    expect(issues.textContent).toContain("location.country");
    expect(issues.textContent).toContain("work_modes");
    expect(screen.getByLabelText("Your profile as JSON")).not.toBeNull();
    await expect(apiClient.request("/v1/me/profile", "get")).rejects.toMatchObject({ status: 404 });
  });

  it("refuses a pasted contact field with the same explanation as onboarding", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    await user.click(screen.getByRole("radio", { name: "Paste a profile" }));
    await user.click(screen.getByLabelText("Your profile as JSON"));
    await user.paste(JSON.stringify({ schema: "profile.v1", email: "ana@example.test" }));
    await user.click(screen.getByRole("button", { name: "Use this profile" }));
    expect((await screen.findByTestId("profile-issues")).textContent.toLowerCase()).toContain(
      "cannot be part of a profile",
    );
  });

  it("lists skills in the design's grid, removes one, and adds one through the row the button opens", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const rows = (): HTMLElement[] => screen.getAllByTestId("profile-skill-row");
    expect(rows()[0]?.className).toContain("grid-cols-[minmax(0,1fr)_88px_104px_76px]");
    const before = rows().length;

    const [firstRemove] = rows().map((row) => within(row).getByRole("button", { name: /^Remove / }));
    if (!firstRemove) throw new Error("no skill row to remove");
    await user.click(firstRemove);
    expect(rows()).toHaveLength(before - 1);

    await user.click(screen.getByRole("button", { name: "+ Add skill" }));
    await user.type(screen.getByLabelText("Skill"), "Elixir");
    await user.type(screen.getByLabelText("Years"), "2");
    await user.selectOptions(screen.getByLabelText("Level"), "expert");
    await user.click(screen.getByRole("button", { name: "Add" }));
    expect(rows()).toHaveLength(before);
    const added = rows().at(-1);
    expect(added?.textContent).toContain("Elixir");
    expect(added?.textContent).toContain("2 years");
    expect(added?.textContent).toContain("Expert");
  });

  it("keeps the keyboard where it was when a skill is removed: the next row's Remove, then + Add skill", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    expect(screen.getAllByTestId("profile-skill-row")).toHaveLength(2);

    screen.getByRole("button", { name: "Remove Go" }).focus();
    await user.keyboard("{Enter}");
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Remove PostgreSQL" }));

    await user.keyboard("{Enter}");
    expect(screen.queryAllByTestId("profile-skill-row")).toHaveLength(0);
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "+ Add skill" }));
  });

  it("names each leadership number with a visible label that stays once a number is typed", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });

    for (const [name, value] of [
      ["People managed", "5"],
      ["Years leading", "3"],
    ] as const) {
      const input = screen.getByRole<HTMLInputElement>("spinbutton", { name });
      const label = screen.getByText(name);
      expect(label.tagName).toBe("LABEL");
      expect(label.getAttribute("for")).toBe(input.id);
      await user.type(input, value);
      expect(input.value).toBe(value);
      expect(screen.getByText(name).tagName).toBe("LABEL");
      expect(input.getAttribute("placeholder")).toBeNull();
      // Label in name: the accessible name is the visible text, nothing else.
      expect(screen.getByRole("spinbutton", { name })).toBe(input);
    }
    expect(screen.getByRole("group", { name: "Leadership" })).not.toBeNull();
  });

  it("offers every country onboarding offers, from the same list", async () => {
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    const select = screen.getByLabelText<HTMLSelectElement>("Country you live in");
    const offered = Array.from(select.options, (option) => option.value).filter((value) => value !== "");
    expect(new Set(offered)).toEqual(new Set(COUNTRY_OPTIONS));
    expect(offered).toHaveLength(COUNTRY_OPTIONS.length);
  });

  it("uses onboarding's wording for the profile and the preferences, and keeps Profile's extra fields", async () => {
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });
    expect(screen.getByLabelText("Languages")).not.toBeNull();
    expect(screen.getByRole("heading", { name: "Where and how do you want to work?" })).not.toBeNull();
    expect(screen.getByRole("option", { name: "Choose a level" })).not.toBeNull();
    for (const label of [
      "Target titles",
      "Seniority",
      "Years of experience",
      "Skills",
      "Country you live in",
      "City (for hybrid and on-site jobs)",
      "Minimum salary",
      "Currency",
      "Period",
      "Basis",
      "Also show jobs that don't publish a salary",
      "Exclude jobs mentioning (optional)",
      "Domains",
      "Leadership",
    ]) {
      expect(screen.queryAllByLabelText(label).length + screen.queryAllByText(label).length).toBeGreaterThan(0);
    }
  });
});

describe("ProfileView for an account with nothing stored yet", () => {
  async function expectEmptyFormAndSources(): Promise<void> {
    expect(await screen.findByRole("button", { name: /save profile/i })).toBeTruthy();
    for (const name of ["Short form", "Paste a profile", "Connect your AI", "Upload CV"]) {
      expect(screen.getByRole("radio", { name })).toBeTruthy();
    }
    expect(screen.queryByRole("alert")).toBeNull();
  }

  it("shows the form when the profile is not found (404)", async () => {
    setMockRouteFailure("GET /v1/me/profile", { status: 404, code: "not_found" });
    renderProfile();
    await expectEmptyFormAndSources();
  });

  it("shows the form when the preferences are not found (404)", async () => {
    setMockRouteFailure("GET /v1/me/preferences", { status: 404, code: "not_found" });
    renderProfile();
    await expectEmptyFormAndSources();
  });

  it("shows an empty form when both are missing", async () => {
    setMockRouteFailure("GET /v1/me/profile", { status: 404, code: "not_found" });
    setMockRouteFailure("GET /v1/me/preferences", { status: 404, code: "not_found" });
    renderProfile();
    await expectEmptyFormAndSources();
    expect(screen.getByTestId("profile-status").textContent).toMatch(/nothing saved yet/i);
  });

  it("shows a retry banner on a real load error, and the form once a retry succeeds", async () => {
    const user = userEvent.setup();
    setMockRouteFailure("GET /v1/me/preferences", { status: 500, code: "internal" });
    renderProfile();
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByText(/couldn.t load your profile/i)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /save profile/i })).toBeNull();

    clearMockRouteFailure("GET /v1/me/preferences");
    await user.click(within(alert).getByRole("button", { name: /try again/i }));
    expect(await screen.findByRole("button", { name: /save profile/i })).toBeTruthy();
  });
});
