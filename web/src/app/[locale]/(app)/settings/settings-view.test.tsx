process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";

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

describe("SettingsView (T094)", () => {
  it("has the data-rights anchor id WP12's account menu points at", async () => {
    renderSettings();
    await screen.findByRole("button", { name: /download/i });
    expect(document.querySelector("#data-rights")).not.toBeNull();
  });

  it("holds exactly two data-rights controls — download and delete — never consents, pause, forget-on-device or history", async () => {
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

  it("explains each right in a sentence before its control", async () => {
    renderSettings();
    await screen.findByRole("button", { name: /download/i });
    const dataRights = document.querySelector<HTMLElement>("#data-rights");
    if (!dataRights) throw new Error("#data-rights not found");
    expect(within(dataRights).getByText(/as a json file/i)).toBeTruthy();
    expect(within(dataRights).getByText(/this can't be undone/i)).toBeTruthy();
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
});
