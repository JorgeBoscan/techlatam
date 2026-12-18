process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { type AiRunScenario, setMockAiRunScenario } from "@/lib/api-mock/ai-run";
import { ApiError } from "@/lib/api-mock/errors";
import { indexedDbStore } from "@/lib/contact-store";

import { watchLateRequests } from "./ai-run-late-requests";
import { AiRunView } from "./ai-run-view";

// The upload card across a CV read that fails, a consent that is still being recorded, and the gate's refusals on the
// CV path (v1-25 WP02 review).

const RUN = "Run this month's AI ranking";
let cvReads: File[];
let stateReads = 0;
let starts = 0;
let cvFailure: Error | undefined;
let consentGate: Promise<void> | undefined;
/** A state read held in flight: it answers with this (an older, "not granted" answer) only when released. */
let heldRead: { answer: unknown; release: () => void; started: boolean } | undefined;

let client: QueryClient;
let late: ReturnType<typeof watchLateRequests>;

function renderPage(scenario: AiRunScenario) {
  setMockAiRunScenario(scenario);
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <AiRunView locale="en" />
    </QueryClientProvider>,
  );
}

const pick = (name = "cv.pdf") => new File(["%PDF stand-in"], name, { type: "application/pdf" });

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  cvReads = [];
  late = watchLateRequests();
  stateReads = 0;
  starts = 0;
  cvFailure = undefined;
  consentGate = undefined;
  heldRead = undefined;
  const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;
  vi.spyOn(apiClient, "request").mockImplementation(async (path: string, method: string, init?: { body?: unknown }) => {
    late.note(path, method);
    if (path === "/v1/ai-run/cv" && init?.body instanceof FormData) {
      cvReads.push(init.body.get("file") as File);
      if (cvFailure) throw cvFailure;
    }
    if (path === "/v1/ai-run" && method === "get") stateReads += 1;
    if (path === "/v1/ai-run" && method === "post") starts += 1;
    if (path === "/v1/ai-run/consent" && method === "post") await consentGate;
    if (heldRead && !heldRead.started && path === "/v1/ai-run" && method === "get") {
      heldRead.started = true;
      const { answer } = heldRead;
      await new Promise<void>((resolve) => {
        if (heldRead) heldRead.release = resolve;
      });
      return answer;
    }
    return real(path, method, init);
  });
  const store = new Map<string, unknown>();
  vi.spyOn(indexedDbStore, "get").mockImplementation((key) => Promise.resolve(store.get(key)));
  vi.spyOn(indexedDbStore, "put").mockImplementation((key, value) => {
    store.set(key, value);
    return Promise.resolve();
  });
});

afterEach(async () => {
  await late.check();
  vi.restoreAllMocks();
});

async function chooseAndRun(user: ReturnType<typeof userEvent.setup>, name?: string): Promise<void> {
  await user.upload(await screen.findByLabelText(/Choose a file/), pick(name));
  await user.click(screen.getByRole("button", { name: RUN }));
}

describe("a CV read that fails keeps the chosen file and puts focus on the error", () => {
  it.each<[string, Error, string]>([
    ["a network error", new Error("offline"), "Something went wrong. Try again."],
    ["a 413", new ApiError(413, "too_large", "big"), "That file is over 5 MB. Choose a smaller one."],
  ])(
    "%s: the file name is still shown, focus is on the message, and Run works without choosing again",
    async (_n, error, text) => {
      const user = userEvent.setup();
      renderPage("available");
      cvFailure = error;
      await chooseAndRun(user);

      // 4 s, not the default 1 s: the gate runs the Go race tests beside this suite (v1-28), and a busy machine was slow here.
      const alert = await screen.findByRole("alert", {}, { timeout: 4000 });
      expect(alert.textContent).toBe(text);
      expect(screen.getByTestId("ai-run-file-name").textContent).toBe("cv.pdf");
      expect(document.activeElement).toBe(alert);

      cvFailure = undefined;
      await user.click(screen.getByRole("button", { name: RUN }));
      await waitFor(() => {
        expect(cvReads).toHaveLength(2);
      });
      expect(cvReads[1]?.name).toBe("cv.pdf");
      // The read now works, so the run goes on to start: wait for it, or it fires inside the next test.
      await waitFor(() => {
        expect(starts).toBe(1);
      });
    },
  );

  it("a 415 (unreadable): focus lands in the card, and Try again brings the upload back with the file still chosen", async () => {
    const user = userEvent.setup();
    renderPage("available");
    await chooseAndRun(user, "scanned.pdf");
    const card = await screen.findByTestId("ai-run-card-unreadable");
    expect(card.contains(document.activeElement)).toBe(true);

    await user.click(within(card).getByRole("button", { name: "Try again" }));
    expect((await screen.findByTestId("ai-run-file-name")).textContent).toBe("scanned.pdf");
  });
});

describe("the consent tick survives a file chosen while it is being recorded", () => {
  it("a state read in flight across the consent POST answers late with 'not granted': the box stays ticked, Run is enabled", async () => {
    const user = userEvent.setup();
    let releaseConsent: () => void = () => undefined;
    consentGate = new Promise<void>((resolve) => {
      releaseConsent = resolve;
    });
    renderPage("fresh");
    const box = await screen.findByRole<HTMLInputElement>("checkbox", { name: /I agree/ });
    const stale = await apiClient.request("/v1/ai-run", "get"); // what the server said before the consent was recorded
    heldRead = { answer: stale, release: () => undefined, started: false };
    void client.refetchQueries({ queryKey: ["ai-run", "state"] }); // the read that is in flight (the focus refetch)
    await waitFor(() => {
      expect(heldRead?.started).toBe(true);
    });

    await user.click(box);
    await user.upload(screen.getByLabelText(/Choose a file/), pick());
    expect(box.checked).toBe(true);
    await act(async () => {
      releaseConsent(); // the consent is recorded, then the old read answers
      await new Promise((resolve) => setTimeout(resolve, 20));
      heldRead?.release();
      await new Promise((resolve) => setTimeout(resolve, 50));
    });

    expect(box.checked).toBe(true);
    expect(box.disabled).toBe(true);
    expect(screen.getByRole("button", { name: RUN }).getAttribute("aria-disabled")).toBeNull();
    expect(screen.getByTestId("ai-run-file-name").textContent).toBe("cv.pdf");
  });

  it("the box stays ticked while the state read after the consent is still in flight", async () => {
    const user = userEvent.setup();
    renderPage("fresh");
    const box = await screen.findByRole<HTMLInputElement>("checkbox", { name: /I agree/ });
    const before = await apiClient.request("/v1/ai-run", "get");
    heldRead = { answer: before, release: () => undefined, started: false };
    await user.click(box); // the consent is recorded; the read that follows is held
    await waitFor(() => {
      expect(heldRead?.started).toBe(true);
    });
    expect(box.checked).toBe(true);
    expect(box.disabled).toBe(true);
    expect(screen.getByRole("button", { name: RUN }).getAttribute("aria-disabled")).toBeNull();
    await act(async () => {
      heldRead?.release();
      await new Promise((resolve) => setTimeout(resolve, 20));
    });
  });

  it("the state is read again after the consent, so the server's own date replaces the one set locally", async () => {
    const user = userEvent.setup();
    renderPage("fresh");
    await user.click(await screen.findByRole("checkbox", { name: /I agree/ }));
    await waitFor(() => {
      expect(screen.getByTestId("ai-run-consent").textContent).toContain("You consented to this AI processing on");
    });
    const reads = stateReads;
    expect(reads).toBeGreaterThanOrEqual(2); // the first load, then the one after the consent
  });
});

describe("the gate's refusals on the CV path show the same cards as a refused start", () => {
  it.each<[AiRunScenario, string]>([
    ["notYetAll", "ai-run-card-notYet"],
    ["tryTomorrow", "ai-run-card-tryTomorrow"],
  ])("a CV read refused with 403 (%s) shows %s and reads the state again", async (scenario, card) => {
    const user = userEvent.setup();
    renderPage("available");
    const file = await screen.findByLabelText(/Choose a file/);
    setMockAiRunScenario(scenario); // the account stopped qualifying since the page loaded
    await user.upload(file, pick());
    await user.click(screen.getByRole("button", { name: RUN }));
    expect(await screen.findByTestId(card)).toBeTruthy();
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
  });

  it("with eligibility already saying no, the upload is not offered", async () => {
    renderPage("notYetAge");
    await screen.findByTestId("ai-run-card-notYet");
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
    expect(screen.queryByLabelText(/Choose a file/)).toBeNull();
  });
});
