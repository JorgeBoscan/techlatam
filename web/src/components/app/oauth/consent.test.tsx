process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { OAUTH_REQUEST_IDS } from "@/lib/api-mock/fixtures/oauth";

import { Consent } from "./consent";

let search = "";
vi.mock("next/navigation", () => ({ useSearchParams: () => new URLSearchParams(search) }));

const assign = vi.fn();

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  assign.mockReset();
  vi.stubGlobal("location", { assign });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function renderConsent(query: string): void {
  search = query;
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <Consent locale="en" />
    </QueryClientProvider>,
  );
}

const open = (id: string): string => `?request=${id}`;

describe("Consent (FR-005, FR-007)", () => {
  it("shows the app, where it returns to, what it gets and how to disconnect", async () => {
    renderConsent(open(OAUTH_REQUEST_IDS.normal));
    expect(screen.getByTestId("oauth-loading")).toBeTruthy();
    const heading = await screen.findByRole("heading", { level: 1 });
    expect(heading.textContent).toBe("Allow Claude to use your techlatam account?");
    expect(screen.getByText("Name given by the app")).toBeTruthy();
    expect(screen.getByTestId("oauth-redirect-host").textContent).toBe("You'll be sent back to claude.ai");
    expect(screen.queryByTestId("oauth-loopback")).toBeNull();
    expect(screen.getByRole("link", { name: "Connect your AI → Your tokens" }).getAttribute("href")).toBe(
      "/en/connect",
    );
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  });

  it("warns when the app runs on the person's own computer", async () => {
    renderConsent(open(OAUTH_REQUEST_IDS.loopback));
    expect((await screen.findByTestId("oauth-loopback")).textContent).toBe("This app runs on your own computer.");
    expect(screen.getByTestId("oauth-redirect-host").textContent).toContain("127.0.0.1");
  });

  it("renders a hostile app name as plain text, never as markup", async () => {
    renderConsent(open(OAUTH_REQUEST_IDS.hostile));
    const container = document.body;
    const name = await screen.findByTestId("oauth-client-name");
    expect(name.textContent).toContain("<script>alert(1)</script>");
    expect(name.children).toHaveLength(0);
    expect(container.querySelector("script")).toBeNull();
  });

  it("Allow sends the browser to exactly the address the API returned, once", async () => {
    const user = userEvent.setup();
    renderConsent(open(OAUTH_REQUEST_IDS.normal));
    const allow = await screen.findByTestId("oauth-allow");
    await user.dblClick(allow);
    await waitFor(() => {
      expect(assign).toHaveBeenCalledWith("/oauth-stub?code=mock-code&state=mock-state");
    });
    expect(assign).toHaveBeenCalledTimes(1);
    expect(allow.getAttribute("aria-disabled")).toBe("true");
    expect(allow.textContent).toBe("Sending you back…");
  });

  it("Cancel sends the browser to the address the API returned for a denial", async () => {
    const user = userEvent.setup();
    renderConsent(open(OAUTH_REQUEST_IDS.normal));
    await user.click(await screen.findByTestId("oauth-cancel"));
    await waitFor(() => {
      expect(assign).toHaveBeenCalledWith("/oauth-stub?error=access_denied&state=mock-state");
    });
    expect(assign).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["an unknown request", open("99999999-9999-4999-8999-999999999999")],
    ["no request", ""],
    ["a malformed request id", "?request=nope"],
    ["the API's invalid_request redirect", "?error=invalid_request"],
  ])("says the link is no longer valid for %s, with no way to approve", async (_name, query) => {
    renderConsent(query);
    expect((await screen.findByTestId("oauth-invalid")).textContent).toBe("Go back to your app and connect again.");
    expect(screen.queryByTestId("oauth-allow")).toBeNull();
  });

  it("says only active accounts can connect apps when the API answers 403", async () => {
    renderConsent(open(OAUTH_REQUEST_IDS.inactive));
    expect((await screen.findByTestId("oauth-inactive")).textContent).toContain("Only active accounts");
    expect(screen.queryByTestId("oauth-allow")).toBeNull();
  });

  it("offers a retry for a server error, and shows the generic error for server_error", async () => {
    const user = userEvent.setup();
    renderConsent(open(OAUTH_REQUEST_IDS.failing));
    await screen.findByTestId("oauth-error");
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    await screen.findByTestId("oauth-error");
  });

  it("shows the generic error, without a retry, for ?error=server_error", () => {
    renderConsent("?error=server_error");
    expect(screen.getByTestId("oauth-error")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });
});
