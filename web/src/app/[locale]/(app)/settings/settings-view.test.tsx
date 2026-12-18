process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mockTransport, resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { SettingsView } from "./settings-view";

function renderPage(client: QueryClient = new QueryClient()) {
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

describe("SettingsView (T094, v1-33)", () => {
  it("sends old /settings#data-rights links to its Privacy card, which links on to the Privacy center", async () => {
    renderPage();
    const link = await screen.findByRole("link", { name: "Open the Privacy center" });
    expect(link.getAttribute("href")).toBe("/en/privacy-center");
    const card = document.querySelector<HTMLElement>("#data-rights");
    expect(card?.contains(link)).toBe(true);
    expect(card?.querySelector("h2")?.textContent).toBe("Privacy");
  });

  it("no longer holds the data rights: no download, delete, consents or device card", async () => {
    renderPage();
    await screen.findByRole("heading", { name: "Account" });
    expect(screen.queryByRole("button", { name: /download/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /delete my account/i })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Consents" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Your data" })).toBeNull();
    expect(screen.queryAllByRole("switch")).toHaveLength(0);
  });

  // Every control on the page, by role and name, so a stray button ("Refresh configuration"), link or switch cannot
  // slip in unnoticed whatever its kind.
  const CONTROLS = [
    "textbox:Email",
    "combobox:Language",
    "combobox:Theme",
    "link:Open the Privacy center",
    "link:Manage tokens",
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
    const { container } = renderPage();
    await screen.findByRole("link", { name: "Open the Privacy center" });
    expect(controls(container)).toEqual(CONTROLS);
  });

  it("the Privacy card's sentence names what the Privacy center holds today", async () => {
    renderPage();
    await screen.findByRole("link", { name: "Open the Privacy center" });
    expect(screen.getByText("Consents, download, delete.")).toBeTruthy();
  });

  it("shows the account email in a disabled field, described by its hint (Account card)", async () => {
    renderPage();
    const email = await screen.findByLabelText("Email");
    const session = await mockTransport.request("/v1/me", "get");
    expect((email as HTMLInputElement).value).toBe(session.email);
    expect((email as HTMLInputElement).disabled).toBe(true);
    expect(email.getAttribute("aria-describedby")).toBe("acc-email-hint");
    expect(document.getElementById("acc-email-hint")?.textContent).toMatch(/from your google account/i);
  });

  it("lists the cards in the design's order, with headings", async () => {
    renderPage();
    await screen.findByRole("heading", { name: "Privacy" });
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
      "Account",
      "Language and theme",
      "Privacy",
      "AI assistant tokens",
    ]);
    expect(screen.getByRole("heading", { level: 1, name: "Settings" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Manage tokens" }).getAttribute("href")).toBe("/en/connect");
  });

  it("builds no digest toggle or minimum-score field: the API has no field for either (backend gap)", async () => {
    renderPage();
    await screen.findByRole("heading", { name: "Account" });
    expect(screen.queryAllByRole("switch")).toHaveLength(0);
    expect(screen.queryByLabelText(/minimum score/i)).toBeNull();
  });

  it("the theme select applies the theme and saves it; it is aria-disabled, never disabled, while saving", async () => {
    const user = userEvent.setup();
    setMockLatencyMs(300);
    renderPage();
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
