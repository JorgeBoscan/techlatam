process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";

import { PreferencesForm } from "./preferences-form";

const pushMock = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock }),
}));

/** The two required fields of step 2 (v0-36): the country, and at least one work mode (Remote if none is ticked). */
async function fillRequired(user: ReturnType<typeof userEvent.setup>): Promise<void> {
  await user.selectOptions(screen.getByLabelText("Country you live in"), "CL");
  const remote = screen.getByRole<HTMLInputElement>("checkbox", { name: "Remote" });
  if (!remote.checked) await user.click(remote);
}

function renderForm() {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <PreferencesForm locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  pushMock.mockClear();
});

describe("PreferencesForm (T066, OnboardingPrefs.dc.html)", () => {
  it("draws every field of the design's card: country, city, work modes, employment types, the salary row and the exclusions", () => {
    renderForm();
    for (const label of [
      "Country you live in",
      "City (for hybrid and on-site jobs)",
      "Minimum salary",
      "Currency",
      "Period",
      "Basis",
      "Exclude jobs mentioning (optional)",
    ]) {
      expect(screen.getByLabelText(label)).not.toBeNull();
    }
    expect(screen.getAllByRole("checkbox").map((box) => box.closest("label")?.textContent)).toEqual([
      "Remote",
      "Hybrid",
      "On-site",
      "Employee",
      "Contractor",
      "Also show jobs that don't publish a salary",
    ]);
    expect(screen.getByRole("group", { name: "Work modes" })).not.toBeNull();
    expect(screen.getByRole("group", { name: "Employment types" })).not.toBeNull();
  });

  it("requires the country and a work mode: it says why, focuses the first, saves nothing and does not move on", async () => {
    const user = userEvent.setup();
    renderForm();

    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(screen.getByTestId("preferences-submit"));

    const country = screen.getByLabelText("Country you live in");
    const group = screen.getByRole("group", { name: "Work modes" });
    expect((await screen.findByText("Choose the country you live in.")).getAttribute("role")).toBe("alert");
    expect(country.getAttribute("aria-invalid")).toBe("true");
    // The work-mode error is danger text under the group with aria-invalid on the group, and no outline (D4).
    const modesAlert = screen.getByText("Choose at least one work mode.");
    expect(modesAlert.getAttribute("role")).toBe("alert");
    expect(modesAlert.className).toContain("text-danger");
    expect(group.getAttribute("aria-invalid")).toBe("true");
    expect(group.getAttribute("aria-describedby")).toBe(modesAlert.id);
    expect(group.className).not.toMatch(/outline|border-danger|ring/);
    expect(document.activeElement).toBe(country);
    expect(pushMock).not.toHaveBeenCalled();
    expect((await apiClient.request("/v1/me", "get")).onboarding.has_preferences).toBe(false);

    await user.selectOptions(country, "MX");
    expect(screen.queryByText("Choose the country you live in.")).toBeNull();
    await user.click(screen.getByTestId("preferences-submit"));
    // Only the work mode is left: the focus moves to the group's first checkbox.
    expect(document.activeElement).toBe(screen.getByRole("checkbox", { name: "Remote" }));
    expect(pushMock).not.toHaveBeenCalled();

    await user.click(screen.getByRole("checkbox", { name: "Remote" }));
    expect(screen.queryByText("Choose at least one work mode.")).toBeNull();
    expect(group.getAttribute("aria-invalid")).toBeNull();
    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
  });

  it("sends On-site as onsite, the value the server and the filters use (FR-021)", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.selectOptions(screen.getByLabelText("Country you live in"), "CL");
    await user.click(screen.getByRole("checkbox", { name: "On-site" }));
    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
    expect((await apiClient.request("/v1/me/preferences", "get")).work_modes).toEqual(["onsite"]);
  });

  it("removes an exclusion by keyboard, one value at a time", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(screen.getByLabelText("Exclude jobs mentioning (optional)"), "PHP{Enter}crypto{Enter}");
    const removeButton = screen.getByRole("button", { name: "Remove PHP" });
    removeButton.focus();
    await user.keyboard("{Enter}");
    expect(screen.queryByText("PHP")).toBeNull();
    expect(screen.getByText("crypto")).not.toBeNull();
  });

  it("surfaces the cap in the UI before any submission, not only once the API rejects it", async () => {
    // One typing call for all 31 values and no per-call delay: the work does not grow with the machine's load.
    const user = userEvent.setup({ delay: null });
    renderForm();

    const excluded = screen.getByLabelText("Exclude jobs mentioning (optional)");
    await user.type(excluded, Array.from({ length: 31 }, (_, i) => `word${String(i)}{Enter}`).join(""));
    // Scoped to the status region: the same text elsewhere on the page would not announce the cap.
    await waitFor(() => {
      expect(screen.getAllByRole("status").find((n) => n.textContent !== "")?.textContent).toBe(
        "You can add up to 30 values.",
      );
    });
  });

  it("rejects an amount that is not a number, explaining why, and does not save", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(screen.getByLabelText("Minimum salary"), "lots");
    await fillRequired(user);
    await user.click(screen.getByTestId("preferences-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("The amount must be between 0 and 10000000.");
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("rejects a salary amount outside the documented bounds", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(screen.getByLabelText("Minimum salary"), "99999999");
    await fillRequired(user);
    await user.click(screen.getByTestId("preferences-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("The amount must be between 0 and 10000000.");
  });

  it("opens with nothing ticked: no work mode or employment type is chosen for the user", () => {
    renderForm();
    for (const box of screen.getAllByRole<HTMLInputElement>("checkbox")) {
      // "Also show jobs that don't publish a salary" is on while Preferences has no value for it.
      expect(box.checked).toBe(box.closest("label")?.textContent.startsWith("Also show") === true);
    }
  });

  it("saves the no-salary choice off, on and off again against a merging server", async () => {
    const user = userEvent.setup();
    const box = "Also show jobs that don't publish a salary";
    for (const expected of [false, true, false]) {
      const { unmount } = renderForm();
      // The form opens on what is stored; the first pass (nothing stored) starts on.
      await waitFor(() => {
        expect(screen.getByRole<HTMLInputElement>("checkbox", { name: box }).checked).toBe(!expected);
      });
      await user.click(screen.getByRole("checkbox", { name: box }));
      await fillRequired(user);
      await user.click(screen.getByTestId("preferences-submit"));
      await waitFor(() => {
        expect(pushMock).toHaveBeenCalledTimes(1);
      });
      pushMock.mockClear();
      expect((await apiClient.request("/v1/me/preferences", "get")).include_no_salary).toBe(expected);
      unmount();
    }
  });

  it("keeps an unreadable amount as typed, so the message points at what the user wrote", async () => {
    const user = userEvent.setup();
    renderForm();
    const amount = screen.getByLabelText<HTMLInputElement>("Minimum salary");
    await user.type(amount, "lots");
    expect(amount.value).toBe("lots");
  });

  it("keeps a decimal amount as typed", async () => {
    const user = userEvent.setup();
    renderForm();
    const amount = screen.getByLabelText<HTMLInputElement>("Minimum salary");
    await user.type(amount, "12.5");
    expect(amount.value).toBe("12.5");
  });

  it("saves what the account's two documents can hold: Preferences, and the profile's preference half when it is needed", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.selectOptions(screen.getByLabelText("Country you live in"), "CL");
    await user.type(screen.getByLabelText("City (for hybrid and on-site jobs)"), "Santiago");
    await user.click(screen.getByRole("checkbox", { name: "Remote" }));
    await user.click(screen.getByRole("checkbox", { name: "Contractor" }));
    await user.type(screen.getByLabelText("Minimum salary"), "4000");
    await user.selectOptions(screen.getByLabelText("Period"), "year");
    await user.selectOptions(screen.getByLabelText("Basis"), "net");
    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });

    const preferences = await apiClient.request("/v1/me/preferences", "get");
    expect(preferences).toMatchObject({
      country: "CL",
      work_modes: ["remote"],
      min_salary: { amount: 4000, currency: "USD" },
    });
    const profile = await apiClient.request("/v1/me/profile", "get");
    expect(profile).toMatchObject({
      location: { country: "CL", city: "Santiago" },
      employment_types: ["contractor"],
      min_salary: { amount: 4000, currency: "USD", period: "year", basis: "net" },
    });
  });

  it("stores the exclusions in both documents: Preferences' excluded keywords and the profile's exclude keywords", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(screen.getByLabelText("Exclude jobs mentioning (optional)"), "PHP{Enter}crypto{Enter}");
    await user.type(screen.getByLabelText("City (for hybrid and on-site jobs)"), "Lima");
    await fillRequired(user);
    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });

    expect((await apiClient.request("/v1/me/preferences", "get")).excluded_keywords).toEqual(["PHP", "crypto"]);
    expect((await apiClient.request("/v1/me/profile", "get")).exclude_keywords).toEqual(["PHP", "crypto"]);
  });

  it("shows an alert when the save fails, and does not move on", async () => {
    const user = userEvent.setup();
    renderForm();
    setMockRouteFailure("PUT /v1/me/preferences", { status: 500, code: "internal" });

    await fillRequired(user);
    await user.click(screen.getByTestId("preferences-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("We could not save your preferences. Please try again.");
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("does not create a profile for an account that skipped step 1 and set nothing only a profile can hold", async () => {
    const user = userEvent.setup();
    renderForm();

    await fillRequired(user);
    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
    expect((await apiClient.request("/v1/me", "get")).onboarding).toEqual({
      has_profile: false,
      has_preferences: true,
      profile_source: null,
      profile_complete: false,
    });
  });

  // The design draws no conversion anywhere; the page must not imply one.
  it("never implies a currency conversion anywhere in the salary copy", () => {
    renderForm();
    expect(screen.queryByText(/exchange rate/i)).toBeNull();
    expect(screen.queryByText(/\d\s*(usd|ars|brl|clp|cop|mxn|pen|uyu)\s*(=|→|->)\s*\d/i)).toBeNull();
    expect(screen.getByLabelText("Currency")).not.toBeNull();
  });

  it("saves and advances to the ranked list when nothing fails validation — preferences are never blocked (F2)", async () => {
    const user = userEvent.setup();
    renderForm();

    await fillRequired(user);
    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
  });

  // Review cycle 6, finding 1: the unit layer has been wrong about this
  // ordering twice already (cycle 2 missed the announce-first race,
  // cycle 6 the data-staleness race the announce fix exposed), so this
  // asserts the ORDER directly rather than only the eventual outcome —
  // a future edit that drops the `await` reds this even though the
  // "saves and advances" test above would still eventually pass.
  it("does not push to the ranked list until the session refetch resolves", async () => {
    const user = userEvent.setup();
    let resolveInvalidate: () => void = () => {
      /* replaced before use below */
    };
    const invalidateSpy = vi.spyOn(QueryClient.prototype, "invalidateQueries").mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveInvalidate = resolve;
        }),
    );

    renderForm();
    await fillRequired(user);
    await user.click(screen.getByTestId("preferences-submit"));

    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalled();
    });
    expect(pushMock).not.toHaveBeenCalled();

    resolveInvalidate();
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });

    invalidateSpy.mockRestore();
  });

  it("goes back to step 1 as an edit, so the resume redirect leaves it there; there is no Skip for now (D5)", () => {
    renderForm();
    expect(screen.getByTestId("preferences-back").getAttribute("href")).toBe("/en/onboarding?edit=1");
    expect(screen.queryByTestId("preferences-skip")).toBeNull();
    expect(screen.queryByText("Skip for now")).toBeNull();
  });
});
