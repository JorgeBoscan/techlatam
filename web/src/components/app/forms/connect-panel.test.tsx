process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import {
  resetMockState,
  setMockLatencyMs,
  setMockRole,
  setMockRouteFailure,
  simulateMockSetProfile,
} from "@/lib/api-mock";

import { ConnectPanel } from "./connect-panel";
import { ProfileForm } from "./profile-form";

const pushMock = vi.fn();
const replaceMock = vi.fn();
let search = "";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock, replace: replaceMock }),
  usePathname: () => "/en/onboarding",
  useSearchParams: () => new URLSearchParams(search),
}));

function withClient(children: React.ReactNode): React.ReactElement {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  pushMock.mockClear();
  replaceMock.mockClear();
  search = "method=connect";
  localStorage.clear();
  sessionStorage.clear();
});

const user = () => userEvent.setup();

async function createToken(name = "Claude on my laptop"): Promise<string> {
  await user().type(screen.getByTestId("token-name"), name);
  await user().click(screen.getByTestId("token-submit"));
  return (await screen.findByTestId("token-value")).textContent;
}

describe("ConnectPanel, idle (v0-36)", () => {
  it("is three stacked cards with numbered h3 headings, the MCP prompt and no link to the Connect page", () => {
    render(withClient(<ConnectPanel locale="en" />));
    expect(screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual([
      "1. Create a token",
      "2. Pick your assistant and copy its setup",
      "3. Copy the prompt",
    ]);
    // Three sibling cards, none nested in another (D1).
    expect(screen.getByTestId("connect-step-token").querySelector("section")).toBeNull();
    expect(screen.getByTestId("connect-step-setup").querySelector("section")).toBeNull();
    expect(screen.getByTestId("prompt-box").querySelector("section")).toBeNull();
    // The prompt names set_profile (the paste variant never does), and the sentence says what to send.
    expect(screen.getByTestId("prompt-box-text").textContent).toContain("set_profile");
    expect(screen.getByTestId("prompt-box").textContent).toContain("Press Continue when it's done.");
    expect(document.querySelector('a[href$="/connect"]')).toBeNull();
    expect(screen.getByTestId("token-name")).not.toBeNull();
    // The assistant tabs are there, on the placeholder.
    expect(screen.getByTestId("setup-tab-claudeDesktop")).not.toBeNull();
  });

  it("shows the MCP prompt in the page's language, still naming set_profile (v0-37)", () => {
    const en = render(withClient(<ConnectPanel locale="en" />));
    const english = screen.getByTestId("prompt-box-text").textContent;
    en.unmount();
    for (const locale of ["es", "pt"] as const) {
      const { unmount } = render(withClient(<ConnectPanel locale={locale} />));
      const shown = screen.getByTestId("prompt-box-text").textContent;
      expect(shown).toContain("set_profile");
      expect(shown).not.toBe(english);
      unmount();
    }
  });

  it("uses no fixed element id twice, so a second token form (the dialog) cannot clash", () => {
    render(withClient(<ConnectPanel locale="en" />));
    const ids = [...document.querySelectorAll("[id]")].map((node) => node.id);
    expect(new Set(ids).size).toBe(ids.length);
    expect(ids).not.toContain("token-once-warning");
    expect(ids).not.toContain("token-name-field");
  });

  it("refuses an empty name with an alert and creates nothing", async () => {
    render(withClient(<ConnectPanel locale="en" />));
    await user().click(screen.getByTestId("token-submit"));
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("Give the token a name so you can recognise it later.");
    expect(screen.getByTestId("token-name").getAttribute("aria-invalid")).toBe("true");
    expect((await apiClient.request("/v1/me/tokens", "get")).tokens).toHaveLength(0);
  });
});

describe("ConnectPanel, token created (v0-36 D3, D6)", () => {
  it("shows the token in place of the name field, with no Done button, and fills it into the setup", async () => {
    render(withClient(<ConnectPanel locale="en" />));
    const token = await createToken();

    expect(token).toMatch(/^tl_/);
    expect(screen.queryByTestId("token-name")).toBeNull();
    expect(screen.queryByTestId("token-submit")).toBeNull();
    expect(screen.queryByTestId("token-confirm")).toBeNull();
    expect(screen.queryByRole("button", { name: /done/i })).toBeNull();
    expect(screen.getByTestId("token-once-warning").getAttribute("role")).toBe("note");
    expect(screen.getByText("Your new token: Claude on my laptop")).not.toBeNull();
    // SetupSteps remounted on "Use a token": the code carries the real token, never the placeholder.
    expect(screen.getByTestId("setup-code-claudeDesktop").textContent).toContain(token);
    expect(screen.getByTestId("setup-code-claudeDesktop").textContent).not.toContain("YOUR_TOKEN");
    expect(screen.getByTestId("setup-mode-token-claudeDesktop")).not.toBeNull();
  });

  it("never writes the token to storage or the URL, nor keeps it in the query cache", async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(<QueryClientProvider client={client}>{<ConnectPanel locale="en" />}</QueryClientProvider>);
    const token = await createToken();

    expect(JSON.stringify(Object.entries(localStorage))).not.toContain(token);
    expect(JSON.stringify(Object.entries(sessionStorage))).not.toContain(token);
    expect(window.location.href).not.toContain(token);
    expect(document.cookie).not.toContain(token);
    expect(
      JSON.stringify(
        client
          .getMutationCache()
          .getAll()
          .map((mutation) => mutation.state.data ?? null),
      ),
    ).not.toContain(token);
    expect(
      JSON.stringify(
        client
          .getQueryCache()
          .getAll()
          .map((query) => query.state.data ?? null),
      ),
    ).not.toContain(token);
  });

  it("does not show the token again when the panel is closed and opened", async () => {
    const first = render(withClient(<ConnectPanel locale="en" />));
    const token = await createToken();
    first.unmount();

    render(withClient(<ConnectPanel locale="en" />));
    expect(screen.queryByTestId("token-value")).toBeNull();
    expect(document.body.textContent).not.toContain(token);
    expect(screen.getByTestId("token-name")).not.toBeNull();
  });
});

describe("Continue on Connect (v0-36 FR-003, FR-004)", () => {
  it("Enter in the token name creates the token and never submits the onboarding form", async () => {
    render(withClient(<ProfileForm locale="en" />));
    await user().type(screen.getByTestId("token-name"), "Claude on my laptop{Enter}");

    expect((await screen.findByTestId("token-value")).textContent).toMatch(/^tl_/);
    // A submit would have asked the server about the profile, which is incomplete: error or navigation.
    expect(screen.queryByText(/hasn't sent a complete profile/)).toBeNull();
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("with no complete profile it stays, says what is missing as an alert, and focuses the panel's first control", async () => {
    render(withClient(<ProfileForm locale="en" />));
    const panel = screen.getByTestId("connect-panel");
    expect(panel.getAttribute("aria-invalid")).toBeNull();

    await user().click(screen.getByTestId("profile-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("Your assistant hasn't sent a complete profile yet.");
    expect(alert.textContent).toContain("country of residence, at least one work mode");
    expect(alert.className).toContain("text-danger");
    expect(panel.getAttribute("aria-invalid")).toBe("true");
    expect(panel.getAttribute("aria-describedby")).toBe(alert.id);
    expect(document.activeElement).toBe(screen.getByTestId("token-name"));
    expect(pushMock).not.toHaveBeenCalled();
    expect(replaceMock).not.toHaveBeenCalled();
  });

  it("clears the error when the method changes", async () => {
    render(withClient(<ProfileForm locale="en" />));
    await user().click(screen.getByTestId("profile-submit"));
    await screen.findByRole("alert");

    await user().click(screen.getByRole("radio", { name: "Paste a profile" }));
    expect(screen.queryByText(/hasn't sent a complete profile/)).toBeNull();
    await user().click(screen.getByRole("radio", { name: "Connect your AI" }));
    expect(screen.getByTestId("connect-panel").getAttribute("aria-invalid")).toBeNull();
  });

  it("goes on to the list step once the server says the profile is complete, and the error is gone", async () => {
    render(withClient(<ProfileForm locale="en" />));
    await user().click(screen.getByTestId("profile-submit"));
    await screen.findByRole("alert");

    simulateMockSetProfile();
    await user().click(screen.getByTestId("profile-submit"));

    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
    await waitFor(() => {
      expect(screen.queryByText(/hasn't sent a complete profile/)).toBeNull();
    });
  });

  it("shows the generic save error, and stays, when the session cannot be fetched", async () => {
    render(withClient(<ProfileForm locale="en" />));
    setMockRouteFailure("GET /v1/me", { status: 500, code: "internal" });
    await user().click(screen.getByTestId("profile-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("We could not save your profile. Please try again.");
    expect(pushMock).not.toHaveBeenCalled();
  });
});
