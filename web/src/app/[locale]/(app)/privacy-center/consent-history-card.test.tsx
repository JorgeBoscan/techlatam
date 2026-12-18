process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import type { Locale } from "@/i18n/locales";
import {
  clearMockRouteFailure,
  mockTransport,
  resetMockState,
  setMockLatencyMs,
  setMockRouteFailure,
} from "@/lib/api-mock";
import { setMockAiRunScenario } from "@/lib/api-mock/ai-run";

import { ConsentHistoryCard } from "./consent-history-card";

function renderCard(locale: Locale = "en") {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <ConsentHistoryCard locale={locale} />
    </QueryClientProvider>,
  );
}

/** The body rows as `[purpose, status, date, version]`. */
function rows(): string[][] {
  return screen
    .getAllByRole("row")
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole("cell")
        .map((cell) => cell.textContent),
    );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("ConsentHistoryCard", () => {
  it("shows Granted with the date and the text version of the latest record", async () => {
    setMockAiRunScenario("available");
    renderCard();
    await screen.findByText("Granted");
    expect(rows()[0]).toEqual(["Monthly AI run (CV reading)", "Granted", "Nov 20, 2026", "ai-run-2026-12"]);
  });

  it("always lists the three purposes in the drawn order; one with no record is Not granted with two dashes", async () => {
    setMockAiRunScenario("fresh");
    renderCard();
    await screen.findAllByText("Not granted");
    expect(rows()).toEqual([
      ["Monthly AI run (CV reading)", "Not granted", "—", "—"],
      ["CV tailoring", "Not granted", "—", "—"],
      ["CV statistics", "Not granted", "—", "—"],
    ]);
  });

  it("shows Withdrawn when the latest record is a withdrawal, over an older grant", async () => {
    setMockAiRunScenario("available");
    await mockTransport.request("/v1/ai-run/consent", "delete");
    renderCard();
    await screen.findByText("Withdrawn");
    const [aiRun] = rows();
    expect(aiRun?.[1]).toBe("Withdrawn");
    expect(aiRun?.[2]).not.toBe("—");
    expect(aiRun?.[3]).toBe("ai-run-2026-12");
    expect(screen.queryByText("Granted")).toBeNull();
  });

  it("goes back to Granted when the consent is given again after a withdrawal", async () => {
    setMockAiRunScenario("available");
    await mockTransport.request("/v1/ai-run/consent", "delete");
    await mockTransport.request("/v1/ai-run/consent", "post");
    renderCard();
    await screen.findByText("Granted");
    expect(screen.queryByText("Withdrawn")).toBeNull();
  });

  it("formats the date in the page's language", async () => {
    setMockAiRunScenario("available");
    renderCard("es");
    await screen.findByText("Concedido");
    expect(rows()[0]?.[2]).toBe("20 nov 2026");
    expect(screen.getByRole("columnheader", { name: "Finalidad" })).toBeTruthy();
  });

  it("while loading shows the heading and the table header, and no row", () => {
    renderCard();
    expect(screen.getByRole("heading", { level: 2, name: "Consent history" })).toBeTruthy();
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([
      "Purpose",
      "Status",
      "Date",
      "Text version",
    ]);
    expect(screen.queryAllByRole("cell")).toHaveLength(0);
    expect(screen.queryByText("Not granted")).toBeNull();
  });

  it("on an error says so in one line and never shows a status; Try again reads it again", async () => {
    const user = userEvent.setup();
    setMockRouteFailure("GET /v1/me/consents", { status: 500, code: "internal", message: "boom" });
    renderCard();
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("We couldn’t load your consent history.");
    expect(screen.queryAllByRole("cell")).toHaveLength(0);
    expect(screen.queryByText("Not granted")).toBeNull();

    clearMockRouteFailure("GET /v1/me/consents");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => {
      expect(screen.getAllByText("Granted")).toHaveLength(1);
    });
  });
});
