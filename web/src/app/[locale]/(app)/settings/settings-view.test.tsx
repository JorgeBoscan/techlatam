process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mockTransport, resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { setMockAiRunScenario } from "@/lib/api-mock/ai-run";
import { indexedDbStore } from "@/lib/contact-store";

import { SettingsView } from "./settings-view";

function renderSettings(client: QueryClient = new QueryClient()) {
  return render(
    <QueryClientProvider client={client}>
      <SettingsView locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

afterEach(() => {
  document.documentElement.classList.remove("dark");
  vi.restoreAllMocks();
});

describe("AI run consent and contact details on this device (v0-42)", () => {
  it("shows the monthly AI run consent as on once given, and turning it off withdraws it (deleting the CV content)", async () => {
    const user = userEvent.setup();
    setMockAiRunScenario("available");
    const spy = vi.spyOn(mockTransport, "request");
    renderSettings();
    const toggle = await screen.findByRole("switch", { name: "Monthly AI run" });
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText(/Turning it off deletes your stored CV content/)).toBeTruthy();

    await user.click(toggle);
    await waitFor(() => {
      expect(toggle.getAttribute("aria-checked")).toBe("false");
    });
    expect(spy.mock.calls.map(([path, method]) => `${method.toUpperCase()} ${path}`)).toContain(
      "DELETE /v1/ai-run/consent",
    );
  });

  it("is off, never pre-ticked, before consent, and turning it on records it", async () => {
    const user = userEvent.setup();
    setMockAiRunScenario("fresh");
    const spy = vi.spyOn(mockTransport, "request");
    renderSettings();
    const toggle = await screen.findByRole("switch", { name: "Monthly AI run" });
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    await user.click(toggle);
    await waitFor(() => {
      expect(toggle.getAttribute("aria-checked")).toBe("true");
    });
    expect(spy.mock.calls.map(([path, method]) => `${method.toUpperCase()} ${path}`)).toContain(
      "POST /v1/ai-run/consent",
    );
  });

  it("Forget on this device clears the encrypted store, and says so", async () => {
    const user = userEvent.setup();
    const clear = vi.spyOn(indexedDbStore, "clear").mockResolvedValue(undefined);
    renderSettings();
    await user.click(await screen.findByRole("button", { name: "Forget on this device" }));
    await screen.findByText("Your contact details were removed from this device.");
    expect(clear).toHaveBeenCalledOnce();
  });

  it("'Keep only for this session' is off by default and remembers the choice", async () => {
    const user = userEvent.setup();
    window.localStorage.removeItem("tl.contactSessionOnly");
    renderSettings();
    const box = await screen.findByRole<HTMLInputElement>("checkbox", { name: "Keep only for this session" });
    expect(box.checked).toBe(false);
    await user.click(box);
    expect(window.localStorage.getItem("tl.contactSessionOnly")).toBe("1");
    expect(box.checked).toBe(true);
    await user.click(box);
    expect(window.localStorage.getItem("tl.contactSessionOnly")).toBe("0");
  });
});

describe("SettingsView (T094)", () => {
  it("has the data-rights anchor id WP12's account menu points at", async () => {
    renderSettings();
    await screen.findByRole("button", { name: /download/i });
    expect(document.querySelector("#data-rights")).not.toBeNull();
  });

  it("holds exactly two data-rights controls — download and delete — in its own card; consents and the device card sit apart", async () => {
    renderSettings();
    await screen.findByRole("button", { name: /download/i });
    const dataRights = document.querySelector<HTMLElement>("#data-rights");
    if (!dataRights) throw new Error("#data-rights not found");
    const scope = within(dataRights);

    // Paired presence (otherwise the absence assertions below would
    // pass vacuously on an empty section — this mission's standing rule).
    expect(scope.getByRole("button", { name: /download/i })).toBeTruthy();
    expect(scope.getByRole("button", { name: /delete my account/i })).toBeTruthy();

    expect(scope.queryAllByRole("switch")).toHaveLength(0);
    expect(scope.queryAllByRole("checkbox")).toHaveLength(0);
    expect(scope.queryByText(/pause my account/i)).toBeNull();
    expect(scope.queryByText(/forget this device/i)).toBeNull();
    expect(scope.queryByText(/consent history/i)).toBeNull();
    expect(scope.queryByRole("button", { name: /^pause$/i })).toBeNull();
  });

  // Every control on the page, by role and name, so a stray button ("Refresh configuration"), link or switch cannot
  // slip in unnoticed whatever its kind.
  const CONTROLS = [
    "textbox:Email",
    "combobox:Language",
    "combobox:Theme",
    "link:Open the Privacy center",
    "link:Manage tokens",
    // v0-42: the monthly AI run consent (Privacy.dc.html:45) and the contact details on this device (:46).
    "switch:Monthly AI run",
    "checkbox:Keep only for this session",
    "button:Forget on this device",
    "status:", // the live region that says it was forgotten
    "button:Download",
    "button:Delete my account",
  ];

  function controls(root: HTMLElement): string[] {
    const selector = "a[href], button, input, select, textarea, summary, [role], [tabindex]";
    return [...root.querySelectorAll<HTMLElement>(selector)]
      .filter((el) => !el.closest("[hidden], [aria-hidden='true']"))
      .map((el) => {
        const role =
          el.getAttribute("role") ??
          ({ A: "link", BUTTON: "button", SELECT: "combobox" } as Record<string, string | undefined>)[el.tagName] ??
          (el.getAttribute("type") === "checkbox" ? "checkbox" : "textbox");
        const labelled =
          el.getAttribute("aria-label") ?? (el as HTMLInputElement).labels?.[0]?.textContent ?? el.textContent;
        return `${role}:${labelled.replace(/\s+/g, " ").trim().replace(/ ?\*$/, "")}`;
      });
  }

  it.each(["user", "admin"] as const)("holds exactly these controls for the %s role, and no other", async (role) => {
    setMockRole(role);
    const { container } = renderSettings();
    await screen.findByRole("button", { name: /download/i });
    await screen.findByRole("switch", { name: "Monthly AI run" });
    expect(controls(container)).toEqual(CONTROLS);
  });

  it("explains each right in a sentence before its control", async () => {
    renderSettings();
    await screen.findByRole("button", { name: /download/i });
    const dataRights = document.querySelector<HTMLElement>("#data-rights");
    if (!dataRights) throw new Error("#data-rights not found");
    expect(within(dataRights).getByText(/as a json file/i)).toBeTruthy();
    expect(within(dataRights).getByText(/this can’t be undone/i)).toBeTruthy();
  });

  it("renders and keeps both data-rights controls usable while every non-allowlisted route fails (T097, component-level smoke test — the full proof is settings-data-rights.spec.ts)", async () => {
    for (const route of [
      "GET /v1/me/profile",
      "PUT /v1/me/profile",
      "GET /v1/me/preferences",
      "PUT /v1/me/preferences",
      "GET /v1/me/tokens",
      "GET /v1/jobs",
    ]) {
      setMockRouteFailure(route, { status: 503, code: "paused", message: "Paused for maintenance." });
    }

    renderSettings();

    await screen.findByRole("button", { name: /download/i });
    expect(screen.getByRole("button", { name: /delete my account/i })).toBeTruthy();
    // No error banner anywhere on the page from the non-allowlisted
    // failures above — Settings issues none of those queries itself.
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows the account email in a disabled field, described by its hint (Account card)", async () => {
    renderSettings();
    const email = await screen.findByLabelText("Email");
    const session = await mockTransport.request("/v1/me", "get");
    expect((email as HTMLInputElement).value).toBe(session.email);
    expect((email as HTMLInputElement).disabled).toBe(true);
    expect(email.getAttribute("aria-describedby")).toBe("acc-email-hint");
    expect(document.getElementById("acc-email-hint")?.textContent).toMatch(/from your google account/i);
  });

  it("lists the cards in the design's order, with headings", async () => {
    renderSettings();
    await screen.findByRole("heading", { name: "Consents" });
    const headings = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
    expect(headings).toEqual([
      "Account",
      "Language and theme",
      "Privacy",
      "AI assistant tokens",
      "Consents",
      "Contact details on this device",
      "Your data",
    ]);
    expect(screen.getByRole("heading", { level: 1, name: "Settings" })).toBeTruthy();
  });

  it("the two link cards go to the data rights below and to Connect your AI", async () => {
    renderSettings();
    const privacy = await screen.findByRole("link", { name: "Open the Privacy center" });
    expect(privacy.getAttribute("href")).toBe("/en/settings#data-rights");
    expect(document.querySelector("#data-rights")).not.toBeNull();
    expect(screen.getByRole("link", { name: "Manage tokens" }).getAttribute("href")).toBe("/en/connect");
  });

  it("builds no digest toggle or minimum-score field: the API has no field for either (backend gap)", async () => {
    renderSettings();
    await screen.findByRole("heading", { name: "Account" });
    // The one switch on the page is the monthly AI run's consent; there is none for a digest.
    await screen.findByRole("switch", { name: "Monthly AI run" });
    expect(screen.getAllByRole("switch")).toHaveLength(1);
    expect(screen.queryByLabelText(/minimum score/i)).toBeNull();
  });

  it("the theme select applies the theme and saves it; it is aria-disabled, never disabled, while saving", async () => {
    const user = userEvent.setup();
    setMockLatencyMs(300);
    renderSettings();
    const theme = await screen.findByRole<HTMLSelectElement>("combobox", { name: "Theme" });
    await user.selectOptions(theme, "dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(theme.getAttribute("aria-disabled")).toBe("true");
    expect(theme.disabled).toBe(false);
    // A change made meanwhile is ignored: the saved value stays.
    await user.selectOptions(theme, "light");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    await waitFor(() => {
      expect(theme.getAttribute("aria-disabled")).toBeNull();
    });
    const session = await mockTransport.request("/v1/me", "get");
    expect(session.theme).toBe("dark");
  });
});
