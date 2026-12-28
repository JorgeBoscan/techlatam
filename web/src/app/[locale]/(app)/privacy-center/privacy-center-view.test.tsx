process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mockTransport, resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { setMockAiRunScenario } from "@/lib/api-mock/ai-run";
import { setMockCvStatisticsScenario } from "@/lib/api-mock/cv-statistics";
import { setMockTailorScenario } from "@/lib/api-mock/tailor";
import { indexedDbStore } from "@/lib/contact-store";

import { PrivacyCenterView } from "./privacy-center-view";

function renderPage(client: QueryClient = new QueryClient()) {
  return render(
    <QueryClientProvider client={client}>
      <PrivacyCenterView locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("AI run consent and contact details on this device (v0-42)", () => {
  it("shows the monthly AI run consent as on once given, and turning it off withdraws it (deleting the CV content)", async () => {
    const user = userEvent.setup();
    setMockAiRunScenario("available");
    const spy = vi.spyOn(mockTransport, "request");
    renderPage();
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
    renderPage();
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
    renderPage();
    await user.click(await screen.findByRole("button", { name: "Forget on this device" }));
    await screen.findByText("Your contact details were removed from this device.");
    expect(clear).toHaveBeenCalledOnce();
  });

  it("'Keep only for this session' is off by default and remembers the choice", async () => {
    const user = userEvent.setup();
    window.localStorage.removeItem("tl.contactSessionOnly");
    renderPage();
    const box = await screen.findByRole<HTMLInputElement>("checkbox", { name: "Keep only for this session" });
    expect(box.checked).toBe(false);
    await user.click(box);
    expect(window.localStorage.getItem("tl.contactSessionOnly")).toBe("1");
    expect(box.checked).toBe(true);
    await user.click(box);
    expect(window.localStorage.getItem("tl.contactSessionOnly")).toBe("0");
  });
});

describe("PrivacyCenterView (v1-33)", () => {
  // v1-76: the card passes each consent state to its row, so a page load reads each state once, not twice.
  it("reads each consent state once on page load", async () => {
    const spy = vi.spyOn(mockTransport, "request");
    renderPage();
    await screen.findByRole("switch", { name: "CV statistics" });
    await new Promise((resolve) => setTimeout(resolve, 20));
    const reads = spy.mock.calls.map(([path, method]) => `${method.toUpperCase()} ${path}`);
    for (const path of ["/v1/ai-run", "/v1/tailor", "/v1/cv-statistics/consent"]) {
      expect(reads.filter((read) => read === `GET ${path}`)).toHaveLength(1);
    }
  });

  it("lists the cards in the design's order, with the page title and intro", async () => {
    renderPage();
    await screen.findByRole("heading", { name: "Consents" });
    expect(screen.getByRole("heading", { level: 1, name: "Privacy center" })).toBeTruthy();
    expect(screen.getByText("Everything you can do with your data, without writing to anyone.")).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
      "Consents",
      "Contact details on this device",
      "Download my data",
      "Pause my account",
      "Consent history",
      "Delete my account",
    ]);
  });

  // Every control on the page, by role and name, so a stray button, link or switch cannot slip in unnoticed.
  const CONTROLS = [
    "switch:Monthly AI run",
    "switch:CV tailoring",
    "switch:CV statistics",
    "textbox:Name",
    "textbox:Email",
    "textbox:Phone",
    "textbox:City",
    "textbox:Profile links",
    "checkbox:Keep only for this session",
    "button:Save on this device",
    "button:Forget on this device",
    "status:", // the live region that says it was saved or forgotten
    "button:Download",
    "button:Pause",
  ];

  function controls(root: HTMLElement): string[] {
    const selector = "a[href], button, input, select, textarea, summary, [role], [tabindex]";
    return [...root.querySelectorAll<HTMLElement>(selector)]
      .filter((el) => !el.closest("[hidden], [aria-hidden='true']"))
      .filter((el) => !["table", "row", "cell", "columnheader"].includes(el.getAttribute("role") ?? ""))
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
    await screen.findByRole("switch", { name: "Monthly AI run" });
    await screen.findByRole("switch", { name: "CV tailoring" });
    await screen.findByRole("switch", { name: "CV statistics" });
    await screen.findByText("Granted");
    expect(controls(container)).toEqual([...CONTROLS, "button:Delete my account", "link:privacy@techlatam.dev"]);
  });

  it("shows the Pause card beside Download, after the three consent switches", async () => {
    renderPage();
    await screen.findByRole("switch", { name: "CV statistics" });
    expect(screen.getByRole("heading", { name: "Pause my account" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Pause" })).toBeTruthy();
    expect(screen.getAllByRole("switch").map((el) => el.getAttribute("aria-label"))).toEqual([
      "Monthly AI run",
      "CV tailoring",
      "CV statistics",
    ]);
  });

  it("explains download and delete in a sentence before each control", async () => {
    renderPage();
    await screen.findByRole("button", { name: /download/i });
    expect(screen.getByText(/as a json file/i)).toBeTruthy();
    expect(screen.getByText(/this can’t be undone/i)).toBeTruthy();
  });

  it("ends with the privacy address as a mailto link", async () => {
    renderPage();
    const link = await screen.findByRole("link", { name: "privacy@techlatam.dev" });
    expect(link.getAttribute("href")).toBe("mailto:privacy@techlatam.dev");
    expect(link.parentElement?.textContent).toBe("Questions or can’t sign in? Write to privacy@techlatam.dev.");
  });

  it("turning the AI run consent on and off updates its history row without a reload", async () => {
    const user = userEvent.setup();
    setMockAiRunScenario("fresh");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "Monthly AI run" });
    const row = (await screen.findByRole("cell", { name: "Monthly AI run (CV reading)" })).closest("tr");
    if (!row) throw new Error("no history row");
    expect(within(row).getByText("Not granted")).toBeTruthy();

    await user.click(toggle);
    await within(row).findByText("Granted");
    await user.click(toggle);
    await within(row).findByText("Withdrawn");
    expect(within(row).queryByText("Granted")).toBeNull();
  });

  it("shows CV tailoring off, never pre-ticked, between Monthly AI run and the history, with the drawn sentence", async () => {
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV tailoring" });
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    expect(screen.getByText("Lets an AI provider tailor your CV content to a job.")).toBeTruthy();
    const names = screen.getAllByRole("switch").map((el) => el.getAttribute("aria-label"));
    expect(names).toEqual(["Monthly AI run", "CV tailoring", "CV statistics"]);
  });

  it("turning CV tailoring on grants it and off withdraws it, and its history row follows without a reload", async () => {
    const user = userEvent.setup();
    const spy = vi.spyOn(mockTransport, "request");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV tailoring" });
    const row = (await screen.findByRole("cell", { name: "CV tailoring" })).closest("tr");
    if (!row) throw new Error("no history row");
    expect(within(row).getByText("Not granted")).toBeTruthy();

    await user.click(toggle);
    await within(row).findByText("Granted");
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    await user.click(toggle);
    await within(row).findByText("Withdrawn");
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    const calls = spy.mock.calls.map(([path, method]) => `${method.toUpperCase()} ${path}`);
    expect(calls).toContain("POST /v1/tailor/consent");
    expect(calls).toContain("DELETE /v1/tailor/consent");
  });

  it("is on only when the consent is granted", async () => {
    setMockTailorScenario("ok");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV tailoring" });
    await waitFor(() => {
      expect(toggle.getAttribute("aria-checked")).toBe("true");
    });
  });

  it("renders and keeps download and delete usable while every non-allowlisted route fails (T097 smoke test; the full proof is settings-data-rights.spec.ts)", async () => {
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

    renderPage();

    await screen.findByRole("button", { name: /download/i });
    expect(screen.getByRole("button", { name: /delete my account/i })).toBeTruthy();
    await screen.findByText("Granted");
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("while the service is paused (v1-46)", () => {
  // Withdrawing and reading stay open (the server allowlists them); a grant answers 503 service_paused and the row
  // shows its own error state, with the switch still off. No new copy.
  it.each([
    ["Monthly AI run", "POST /v1/ai-run/consent"],
    ["CV tailoring", "POST /v1/tailor/consent"],
    ["CV statistics", "POST /v1/cv-statistics/consent"],
  ])("a refused grant of %s keeps the switch off and shows the row's error", async (name, route) => {
    const user = userEvent.setup();
    setMockAiRunScenario("fresh");
    setMockRouteFailure(route, { status: 503, code: "service_paused", message: "Paused." });
    renderPage();
    const toggle = await screen.findByRole("switch", { name });
    expect(toggle.getAttribute("aria-checked")).toBe("false");

    await user.click(toggle);
    const alert = await screen.findByRole("alert");
    expect(alert.textContent.length).toBeGreaterThan(0);
    expect(toggle.getAttribute("aria-checked")).toBe("false");
  });
});

describe("CV statistics consent (v1-45)", () => {
  const SENTENCE =
    "Use your CV content and results, without personal details, for group statistics (groups of 20 or more). Off by default.";
  const calls = (spy: { mock: { calls: unknown[][] } }): string[] =>
    spy.mock.calls.map(([path, method]) => `${String(method).toUpperCase()} ${String(path)}`);

  it("is the third row, off by default (never pre-ticked), labelled, with the drawn sentence and a 44 px row", async () => {
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    expect((toggle as HTMLInputElement).id).toBe("consent-cv-statistics");
    // The label is tied to the switch (clicking its text reaches it) and the sentence describes it.
    const label = document.querySelector<HTMLLabelElement>('label[for="consent-cv-statistics"]');
    expect(label?.textContent).toContain("CV statistics");
    expect(screen.getByText(SENTENCE).id).toBe("consent-cv-statistics-description");
    expect(toggle.getAttribute("aria-describedby")).toBe("consent-cv-statistics-description");
    expect(label?.className).toContain("min-h-11");
  });

  it("a click grants (POST) and a second click withdraws (DELETE); the history row follows", async () => {
    const user = userEvent.setup();
    const spy = vi.spyOn(mockTransport, "request");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    const row = (await screen.findByRole("cell", { name: "CV statistics" })).closest("tr");
    if (!row) throw new Error("no history row");
    expect(within(row).getByText("Not granted")).toBeTruthy();

    await user.click(toggle);
    await within(row).findByText("Granted");
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    expect(calls(spy)).toContain("POST /v1/cv-statistics/consent");
    expect(calls(spy)).not.toContain("DELETE /v1/cv-statistics/consent");

    await user.click(toggle);
    await within(row).findByText("Withdrawn");
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    expect(calls(spy)).toContain("DELETE /v1/cv-statistics/consent");
  });

  it("clicking the label text turns it on, and Space on the focused switch turns it off", async () => {
    const user = userEvent.setup();
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    await user.click(screen.getByText(SENTENCE));
    await waitFor(() => {
      expect(toggle.getAttribute("aria-checked")).toBe("true");
    });
    toggle.focus();
    await user.keyboard(" ");
    await waitFor(() => {
      expect(toggle.getAttribute("aria-checked")).toBe("false");
    });
  });

  it("is on when the consent is granted at the current text version", async () => {
    setMockCvStatisticsScenario("granted");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    expect(toggle.getAttribute("aria-checked")).toBe("true");
  });

  it("is not checked when the granted version is stale: the person is asked again", async () => {
    setMockCvStatisticsScenario("stale");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    // The history still says Granted (the old text), while the switch asks again.
    const row = (await screen.findByRole("cell", { name: "CV statistics" })).closest("tr");
    if (!row) throw new Error("no history row");
    await within(row).findByText("Granted");
    expect(toggle.getAttribute("aria-checked")).toBe("false");
  });

  it("is pending while a request runs: aria-disabled, and a second press sends nothing", async () => {
    const user = userEvent.setup();
    setMockLatencyMs(200);
    const spy = vi.spyOn(mockTransport, "request");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    await user.click(toggle);
    await waitFor(() => {
      expect(toggle.getAttribute("aria-disabled")).toBe("true");
    });
    await user.click(toggle);
    await waitFor(() => {
      expect(toggle.getAttribute("aria-disabled")).toBeNull();
    });
    expect(calls(spy).filter((c) => c.endsWith("/v1/cv-statistics/consent") && !c.startsWith("GET"))).toEqual([
      "POST /v1/cv-statistics/consent",
    ]);
  });

  it("leaves the row out when the state can't be read (unavailable), keeping the other switches", async () => {
    setMockCvStatisticsScenario("unavailable");
    renderPage();
    await screen.findByRole("switch", { name: "CV tailoring" });
    await screen.findByRole("cell", { name: "CV statistics" });
    expect(screen.queryByRole("switch", { name: "CV statistics" })).toBeNull();
  });

  it("stays on the page for a paused account, next to the other two switches, and still toggles", async () => {
    const user = userEvent.setup();
    await mockTransport.request("/v1/me/pause", "post");
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    expect(screen.getAllByRole("switch")).toHaveLength(3);
    await user.click(toggle);
    await waitFor(() => {
      expect(toggle.getAttribute("aria-checked")).toBe("true");
    });
    await user.click(toggle);
    await waitFor(() => {
      expect(toggle.getAttribute("aria-checked")).toBe("false");
    });
  });

  it("says so when the choice can't be saved", async () => {
    const user = userEvent.setup();
    renderPage();
    const toggle = await screen.findByRole("switch", { name: "CV statistics" });
    setMockRouteFailure("POST /v1/cv-statistics/consent", { status: 503, code: "unavailable", message: "No." });
    await user.click(toggle);
    expect((await screen.findByRole("alert")).textContent).toBe("We couldn’t save your choice. Try again.");
    expect(toggle.getAttribute("aria-checked")).toBe("false");
  });
});
