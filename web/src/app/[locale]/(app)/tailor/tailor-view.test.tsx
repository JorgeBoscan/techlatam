process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { StrictMode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { MOCK_ORIGINAL_CONTENT, MOCK_TAILORED_CONTENT } from "@/lib/api-mock/fixtures/tailor";
import { setMockTailorScenario, type TailorScenario } from "@/lib/api-mock/tailor";

import { OriginalCvCard } from "./tailor-cards";
import { TailorView } from "./tailor-view";

const JOB = jobRecords[3]?.job;
if (!JOB) throw new Error("fixture missing");

vi.mock("next/navigation", () => ({
  useSearchParams: () => new URLSearchParams(`id=${JOB.id}`),
  useParams: () => ({ locale: "en" }),
}));

const spyRequest = () => vi.spyOn(apiClient, "request");
let request: ReturnType<typeof spyRequest>;
const runs = (): number => request.mock.calls.filter((c) => c[0] === "/v1/tailor/{job_id}").length;

const READY_STATE = {
  consent: { granted: true, text_version: "v", current_text_version: "v" },
  allowance: { used: 0, limit: 3, resets_at: "2027-01-01T00:00:00Z" },
  has_cv_content: true,
};

/** `cached` puts the state in the cache first, so the page is ready on its very first render (the strict-mode case). */
function renderPage(scenario: TailorScenario, cached = false) {
  setMockTailorScenario(scenario);
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  if (cached) client.setQueryData(["tailor", "state"], READY_STATE);
  const tree = (
    <StrictMode>
      <QueryClientProvider client={client}>
        <TailorView locale="en" />
      </QueryClientProvider>
    </StrictMode>
  );
  return { ...render(tree), tree };
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  request = spyRequest();
});
afterEach(() => {
  request.mockRestore();
});

describe("the tailoring page", () => {
  it("runs once on arrival, even under strict mode and re-renders, and shows the result as drawn", async () => {
    const { rerender, tree } = renderPage("ok");
    await screen.findByText(MOCK_TAILORED_CONTENT.summary ?? "");
    rerender(tree);
    expect(runs()).toBe(1);
    expect(screen.getByRole("heading", { level: 1, name: "Tailor your CV" })).toBeTruthy();
    expect(
      await screen.findByText(`For ${JOB.title} at ${JOB.company} · 2 of 3 tailorings left this month`),
    ).toBeTruthy();
    for (const name of ["Regenerate", "Download DOCX", "Download PDF"]) {
      expect(screen.getByRole("button", { name })).toBeTruthy();
    }
    expect(screen.getByText("Made by AI")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "What changed" })).toBeTruthy();
    expect(screen.getByText("Terraform")).toBeTruthy();
    expect(
      screen.getByText(
        "Your name and contact details are added on this device when you download. They never reach our servers.",
      ),
    ).toBeTruthy();
    // The response's own original sits beside the tailored card, not the tailored text.
    const original = screen.getByTestId("tailor-original");
    expect(within(original).getByText(MOCK_ORIGINAL_CONTENT.summary ?? "")).toBeTruthy();
    expect(within(original).getByText("Mentored two junior developers.")).toBeTruthy();
    expect(within(screen.getByTestId("tailor-tailored")).queryByText("Mentored two junior developers.")).toBeNull();
  });

  it("does not run twice when it is ready on the first render (the strict-mode double effect)", async () => {
    renderPage("ok", true);
    await screen.findByText(MOCK_TAILORED_CONTENT.summary ?? "");
    expect(runs()).toBe(1);
  });

  it("Regenerate runs exactly one more", async () => {
    renderPage("ok");
    await screen.findByText(MOCK_TAILORED_CONTENT.summary ?? "");
    await userEvent.click(screen.getByRole("button", { name: "Regenerate" }));
    await waitFor(() => {
      expect(runs()).toBe(2);
    });
    await screen.findByText("For " + JOB.title + " at " + JOB.company + " · 1 of 3 tailorings left this month");
  });

  it("asks for consent first, with the box unticked, and never runs", async () => {
    renderPage("no_consent");
    const box = await screen.findByRole("checkbox", { name: "I agree to my CV content being processed this way" });
    expect((box as HTMLInputElement).checked).toBe(false);
    expect(runs()).toBe(0);
  });

  it.each([
    ["used", "You've used this month's tailorings", 0],
    ["no_cv", "Tailoring needs your CV content", 0],
    ["paused", "AI features are paused", 1],
    ["budget", "AI features are paused until next month", 1],
    ["running", "A tailoring is already in progress", 1],
    ["error", "CV tailoring is unavailable right now, try again later", 1],
  ] as const)("%s shows its card (%i runs)", async (scenario, title, count) => {
    renderPage(scenario);
    expect(await screen.findByText(title)).toBeTruthy();
    expect(runs()).toBe(count);
  });

  it("a 503 `paused` on the state read is an ordinary read error, retried like any 5xx", async () => {
    const paused = new ApiError(503, "paused", "paused", { error: { code: "paused", message: "paused" } });
    const read = vi.fn((path: string) =>
      path === "/v1/tailor" ? Promise.reject(paused) : Promise.reject(new Error()),
    );
    request.mockImplementation(read);
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      renderPage("ok");
      // Two retries (1 s, then 2 s) before the read error shows.
      await vi.advanceTimersByTimeAsync(3000);
      expect(await screen.findByRole("alert")).toBeTruthy();
      expect(screen.queryByText("AI features are paused")).toBeNull();
      expect(read.mock.calls.filter((c) => c[0] === "/v1/tailor")).toHaveLength(3);
      expect(runs()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it("an error's Try again is the only way it runs again", async () => {
    renderPage("error");
    await userEvent.click(await screen.findByRole("button", { name: "Try again" }));
    await waitFor(() => {
      expect(runs()).toBe(2);
    });
  });
});

describe("OriginalCvCard", () => {
  it("draws the summary, then each role as Title · Company · N years with its bullets", () => {
    render(<OriginalCvCard locale="en" content={MOCK_TAILORED_CONTENT} />);
    expect(screen.getByText("Original CV content")).toBeTruthy();
    expect(screen.getByText(MOCK_TAILORED_CONTENT.summary ?? "")).toBeTruthy();
    expect(screen.getByText("Senior Backend Engineer · Zorblax Payments · 4 years")).toBeTruthy();
    expect(screen.getByText("Backend Developer · Quillfeather Labs · 4 years")).toBeTruthy();
    expect(screen.getByText("Moved the checkout flow of a PHP monolith to Go.")).toBeTruthy();
  });
});
