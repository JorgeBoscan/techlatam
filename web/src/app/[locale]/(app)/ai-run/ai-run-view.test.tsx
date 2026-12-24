process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";
import {
  type AiRunScenario,
  MOCK_AI_RUN_CONSENT_AT,
  MOCK_AI_RUN_CONTACT,
  setMockAiRunScenario,
} from "@/lib/api-mock/ai-run";
import { indexedDbStore } from "@/lib/contact-store";
import en from "@/locales/en/ai-run.json";
import es from "@/locales/es/ai-run.json";
import pt from "@/locales/pt/ai-run.json";

import { dayOf, longDate } from "./ai-run-format";
import { watchLateRequests } from "./ai-run-late-requests";
import { AiRunView } from "./ai-run-view";

interface Call {
  path: string;
  method: string;
  body: unknown;
  /** The whole init the caller passed (params, query, headers, body), not only the body. */
  init: unknown;
}

let calls: Call[];
let failVotes: boolean;
let stored: Map<string, unknown>;
let pinnedState: unknown;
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

/** The server's state for a scenario, with the day the next CV upload opens set to a fixed one. */
async function readState(scenario: AiRunScenario, nextUploadOn: string): Promise<unknown> {
  setMockAiRunScenario(scenario);
  const state = (await apiClient.request("/v1/ai-run", "get")) as { cv: object };
  return { ...state, cv: { ...state.cv, next_upload_on: nextUploadOn } };
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  calls = [];
  late = watchLateRequests();
  failVotes = false;
  pinnedState = undefined;
  stored = new Map();
  // Every request goes through the real stand-in, and is written down on the way.
  const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;
  vi.spyOn(apiClient, "request").mockImplementation((path: string, method: string, init?: { body?: unknown }) => {
    calls.push({ path, method, body: init?.body, init });
    late.note(path, method);
    if (failVotes && path === "/v1/ai-run/{id}/vote") return Promise.reject(new Error("offline"));
    if (pinnedState && path === "/v1/ai-run" && method === "get") return Promise.resolve(pinnedState);
    return real(path, method, init);
  });
  // jsdom has no IndexedDB: the contact store's database is a Map here (the real one is covered in the e2e spec).
  vi.spyOn(indexedDbStore, "get").mockImplementation((key) => Promise.resolve(stored.get(key)));
  vi.spyOn(indexedDbStore, "put").mockImplementation((key, value) => {
    stored.set(key, value);
    return Promise.resolve();
  });
  vi.spyOn(indexedDbStore, "clear").mockImplementation(() => {
    stored.clear();
    return Promise.resolve();
  });
});

afterEach(async () => {
  await late.check();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const requests = (): string[] => calls.map((call) => `${call.method.toUpperCase()} ${call.path}`);

describe("the page header", () => {
  it("shows the title and 'Used this month: 0 of 1 · resets <date>'", async () => {
    renderPage("available");
    expect(await screen.findByRole("heading", { level: 1, name: "Monthly AI run" })).toBeTruthy();
    expect(await screen.findByText(/^Used this month: 0 of 1 · resets /)).toBeTruthy();
  });

  it("shows no 'of N' when the server names no limit (an admin)", async () => {
    renderPage("unlimited");
    const pill = await screen.findByText(/^Used this month: 3 · resets /);
    expect(pill.textContent).not.toContain(" of ");
  });
});

describe("consent and the run button", () => {
  it("never pre-ticks the consent box, and the run button is disabled until it is ticked", async () => {
    const user = userEvent.setup();
    renderPage("fresh");
    const box = await screen.findByRole<HTMLInputElement>("checkbox", {
      name: "I agree to my CV being processed this way",
    });
    expect(box.checked).toBe(false);

    const run = screen.getByRole("button", { name: "Run this month's AI ranking" });
    expect(run.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText("Tick the consent above to run.")).toBeTruthy();
    await user.click(run);
    expect(requests()).toEqual(["GET /v1/ai-run"]);
  });

  it("ticking records the consent, keeps the card with a disabled ticked box and today's date, and enables the button", async () => {
    const user = userEvent.setup();
    renderPage("fresh");
    await user.click(await screen.findByRole("checkbox", { name: /I agree/ }));

    await waitFor(() => {
      expect(screen.getByTestId("ai-run-consent").textContent).toContain(
        `You consented to this AI processing on ${dayOf("en", new Date().toISOString())}.`,
      );
    });
    const box = within(screen.getByTestId("ai-run-consent")).getByRole<HTMLInputElement>("checkbox", {
      name: /I agree/,
    });
    expect(box.checked).toBe(true);
    expect(box.disabled).toBe(true);
    expect(requests()).toContain("POST /v1/ai-run/consent");
    expect(
      screen.getByRole("button", { name: "Run this month's AI ranking" }).getAttribute("aria-disabled"),
    ).toBeNull();
  });

  it("names OpenRouter, the hosts from the API and zero retention, as approved (C-009), and not 'in the United States'", async () => {
    renderPage("fresh");
    const card = await screen.findByTestId("ai-run-consent");
    const text = card.textContent;
    expect(text).toContain(
      "Processed by OpenRouter, a US company, through OpenAI and Microsoft Azure, which may process it outside your country and do not keep it (zero data retention).",
    );
    expect(text).toContain("techlatam never stores the file or your contact details; they stay on this device.");
    expect(text).not.toContain("in the United States");
    expect(within(card).getByRole("link", { name: "Read the privacy policy" }).getAttribute("href")).toBe(
      "/en/privacy",
    );
  });

  it("once consent is current the card stays: ticked, disabled, with the consent date, and sends nothing", async () => {
    const user = userEvent.setup();
    renderPage("available");
    const card = await screen.findByTestId("ai-run-consent");
    const box = within(card).getByRole<HTMLInputElement>("checkbox", {
      name: "I agree to my CV being processed this way",
    });
    expect(box.checked).toBe(true);
    expect(box.disabled).toBe(true);
    expect(card.textContent).toContain(
      `You consented to this AI processing on ${dayOf("en", MOCK_AI_RUN_CONSENT_AT)}.`,
    );
    expect(within(card).getByRole("link", { name: "Read the privacy policy" })).toBeTruthy();
    await user.click(box);
    expect(requests()).toEqual(["GET /v1/ai-run"]);
  });
});

describe("every state the server reports shows its card", () => {
  it.each<[AiRunScenario, string, string]>([
    ["used", "Already used this month", "You've used this month's AI run"],
    ["paused", "Monthly AI budget spent", "AI features are paused until next month"],
    ["cooldown", "CV upload not available yet", "You can upload a new CV on "],
    ["correction", "Correction window open", "Check what we read from your CV"],
    ["running", "Running", "Ranking your matches…"],
    ["unavailable", "Unavailable", "AI is unavailable right now, try again later"],
    ["noMatches", "No matches yet", "No matches to rank yet"],
    ["failed", "Something went wrong", "We couldn't finish your ranking"],
  ])("%s", async (scenario, label, title) => {
    renderPage(scenario);
    const card = await screen.findByText(label);
    expect(card.closest("[data-testid^='ai-run-card-']")?.textContent).toContain(title);
  });

  it.each<[AiRunScenario, string, string]>([
    ["used", "See my AI ranking", "#ai-run-results"],
    ["paused", "Edit profile", "/en/profile"],
    ["correction", "Review profile", "/en/profile"],
    ["noMatches", "Edit profile", "/en/profile"],
  ])("%s: the action link '%s' goes to %s", async (scenario, name, href) => {
    renderPage(scenario);
    expect((await screen.findByRole("link", { name })).getAttribute("href")).toBe(href);
  });

  // v1-28 FR-003: a running card with no CV read on this page is titled without the CV, in each language.
  it.each([
    ["en", "Ranking your matches…", "Reading CV"],
    ["es", "Ordenando tus coincidencias…", "Leyendo el CV"],
    ["pt", "Ordenando suas correspondências…", "Lendo o currículo"],
  ] as const)("the running card, %s: a title with no CV and no reading step", async (locale, title, reading) => {
    setMockAiRunScenario("running");
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <AiRunView locale={locale} />
      </QueryClientProvider>,
    );
    const tracker = await screen.findByTestId("ai-run-progress");
    expect(screen.getByTestId("ai-run-card-running").textContent).toContain(title);
    expect(within(tracker).queryByText(reading)).toBeNull();
  });

  it("the running card has the progress tracker (a reload mid-run: Ranking matches alone, active) and no upload card", async () => {
    renderPage("running");
    const tracker = await screen.findByTestId("ai-run-progress");
    expect(within(tracker).queryByText("Reading CV")).toBeNull();
    expect(within(tracker).getByText("Ranking matches").closest("li")?.getAttribute("data-state")).toBe("active");
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
  });

  // v1-63 FR-013: the upload is hidden while the CV part can't be replaced, so the card says when it opens. Only then:
  // a no-matches card with no cooldown date (nothing to rank, or a 409 refusal) keeps the text that points at the upload.
  describe("the no-matches card's sentence", () => {
    const UPLOAD_TEXT = /Upload your CV below to build your profile/;
    const NEXT_UPLOAD = "2099-03-05";

    it("in a CV cooldown names the date the next upload opens, and no longer points at the upload", async () => {
      pinnedState = await readState("noMatchesCooldown", NEXT_UPLOAD);
      renderPage("noMatchesCooldown");
      const card = (await screen.findByText("No matches to rank yet")).closest("[data-testid^='ai-run-card-']");
      expect(card?.textContent).toContain(`Edit your profile, or upload a new CV from ${longDate("en", NEXT_UPLOAD)}.`);
      expect(card?.textContent).not.toMatch(UPLOAD_TEXT);
      expect(screen.queryByTestId("ai-run-upload")).toBeNull();
    });

    it("with no cooldown keeps the sentence that points at the upload below, and no date", async () => {
      renderPage("noMatches");
      const card = (await screen.findByText("No matches to rank yet")).closest("[data-testid^='ai-run-card-']");
      expect(card?.textContent).toMatch(UPLOAD_TEXT);
      expect(card?.textContent).not.toContain("upload a new CV from");
    });

    it("on a 409 no_matches refusal (no cooldown date) keeps the current sentence", async () => {
      const user = userEvent.setup();
      setMockRouteFailure("POST /v1/ai-run", { status: 409, code: "no_matches" });
      renderPage("available");
      await user.click(await screen.findByRole("button", { name: "Run this month's AI ranking" }));
      const card = (await screen.findByText("No matches to rank yet")).closest("[data-testid^='ai-run-card-']");
      expect(card?.textContent).toMatch(UPLOAD_TEXT);
      expect(card?.textContent).not.toContain("upload a new CV from");
    });

    it.each([
      ["es", es.states.noMatches.bodyCooldown],
      ["pt", pt.states.noMatches.bodyCooldown],
    ])("%s has the cooldown sentence, with the date in it", (_locale, sentence) => {
      expect(sentence).toContain("{date}");
    });
  });

  it("the cooldown card runs on the current profile, with no file", async () => {
    const user = userEvent.setup();
    renderPage("cooldown");
    await user.click(await screen.findByRole("button", { name: "Run on current profile" }));
    await waitFor(() => {
      expect(requests()).toContain("POST /v1/ai-run");
    });
    expect(requests()).not.toContain("POST /v1/ai-run/cv");
  });

  it("the correction window leaves the upload card where it is", async () => {
    renderPage("correction");
    await screen.findByTestId("ai-run-card-correction");
    expect(screen.getByTestId("ai-run-upload")).toBeTruthy();
  });

  it("an 'used' month shows the ranking from the server, with its vote, below the card", async () => {
    renderPage("used");
    expect(await screen.findByRole("heading", { name: "Results" })).toBeTruthy();
    expect(requests()).toContain("GET /v1/ai-run/{id}");
  });
});

describe("the abuse controls' cards (FR-007, FR-008, FR-009)", () => {
  const NOT_YET = "Your AI run isn't available yet";

  it.each<[AiRunScenario, string[]]>([
    ["notYetAge", ["Account age: 3 of 7 days · days left: 4"]],
    ["notYetOnboarding", ["Set up your profile and preferences."]],
    ["notYetDays", ["Days you used TechLatam: 1 of 2"]],
    [
      "notYetAll",
      [
        "Account age: 3 of 7 days · days left: 4",
        "Set up your profile and preferences.",
        "Days you used TechLatam: 1 of 2",
      ],
    ],
  ])("%s: one line per missing condition, and no upload or run controls", async (scenario, lines) => {
    renderPage(scenario);
    const card = (await screen.findByText(NOT_YET)).closest("[data-testid='ai-run-card-notYet']");
    expect(card).toBeTruthy();
    expect(
      within(card as HTMLElement)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(lines);
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
    expect(screen.queryByTestId("ai-run-consent")).toBeNull();
    expect(screen.queryByRole("button", { name: "Run this month's AI ranking" })).toBeNull();
  });

  it("links to onboarding step 1 only when the profile is what is missing", async () => {
    renderPage("notYetOnboarding");
    expect((await screen.findByRole("link", { name: "Finish onboarding" })).getAttribute("href")).toBe(
      "/en/onboarding",
    );
  });

  it.each<AiRunScenario>(["notYetAge", "notYetDays"])("%s has no onboarding link", async (scenario) => {
    renderPage(scenario);
    await screen.findByText(NOT_YET);
    expect(screen.queryByRole("link", { name: "Finish onboarding" })).toBeNull();
  });

  it("try tomorrow names the time the cap resets, in the viewer's own zone, with no controls", async () => {
    renderPage("tryTomorrow");
    const card = (await screen.findByText("Busy today")).closest("[data-testid='ai-run-card-tryTomorrow']");
    const now = new Date();
    const midnight = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 1));
    const time = new Intl.DateTimeFormat("en", { timeStyle: "short" }).format(midnight);
    expect(card?.textContent).toContain(`Try again after ${time}`);
    expect(card?.textContent).toContain(`It opens again at ${time}.`);
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("a start the server refuses after the page loaded shows the card and reads the state again", async () => {
    const user = userEvent.setup();
    renderPage("available");
    const run = await screen.findByRole("button", { name: "Run this month's AI ranking" });
    setMockAiRunScenario("notYetAll"); // the account stopped qualifying since the page loaded
    await user.click(run);
    const card = await screen.findByTestId("ai-run-card-notYet");
    await waitFor(() => {
      expect(within(card).getAllByRole("listitem")).toHaveLength(3); // the lines come from the fresh state
    });
    expect(requests().filter((entry) => entry === "GET /v1/ai-run").length).toBeGreaterThan(1);
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
  });

  it("a refused start for a full cap shows try tomorrow", async () => {
    const user = userEvent.setup();
    renderPage("available");
    const run = await screen.findByRole("button", { name: "Run this month's AI ranking" });
    setMockAiRunScenario("tryTomorrow");
    await user.click(run);
    expect(await screen.findByTestId("ai-run-card-tryTomorrow")).toBeTruthy();
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
  });
});

describe("running a ranking", () => {
  function pickFile(name = "cv.pdf") {
    return new File(["%PDF stand-in"], name, { type: "application/pdf" });
  }

  it("without a file runs on the current profile: POST /v1/ai-run, no CV request, no body", async () => {
    const user = userEvent.setup();
    renderPage("available");
    await user.click(await screen.findByRole("button", { name: "Run this month's AI ranking" }));
    await screen.findByTestId("ai-run-card-running");
    expect(requests()).toEqual(["GET /v1/ai-run", "POST /v1/ai-run", "GET /v1/ai-run", "GET /v1/ai-run/{id}"]);
    expect(calls.find((call) => call.path === "/v1/ai-run" && call.method === "post")?.body).toBeUndefined();
  });

  it("when a file is optional the heading says so and the help offers to skip it", async () => {
    renderPage("available");
    expect(await screen.findByRole("heading", { name: "Upload your CV (optional)" })).toBeTruthy();
    expect(screen.getByText(/^Skip this to run the AI ranking on your current profile\./)).toBeTruthy();
  });

  it("with a file reads the CV first, then starts the run", async () => {
    const user = userEvent.setup();
    renderPage("available");
    await user.upload(await screen.findByLabelText(/Choose a file/), pickFile());
    expect(screen.getByTestId("ai-run-file-name").textContent).toBe("cv.pdf");
    await user.click(screen.getByRole("button", { name: "Run this month's AI ranking" }));
    await screen.findByTestId("ai-run-card-running");
    // The card shows while the CV is still being read: wait for the start, or it fires after the test, in the next one.
    await waitFor(() => {
      expect(requests().filter((entry) => entry.startsWith("POST"))).toEqual(["POST /v1/ai-run/cv", "POST /v1/ai-run"]);
    });
    const cv = calls.find((call) => call.path === "/v1/ai-run/cv");
    expect(cv?.body).toBeInstanceOf(FormData);
  });

  it("with no matches the upload shows, and the run needs a file: a click without one starts nothing", async () => {
    const user = userEvent.setup();
    renderPage("noMatches");
    const run = await screen.findByRole("button", { name: "Run this month's AI ranking" });
    expect(screen.getByText(/Upload your CV below to build your profile/)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Upload your CV" })).toBeTruthy();
    expect(screen.getByText("Remove sensitive data (photo, ID numbers, health) before uploading.")).toBeTruthy();
    expect(screen.queryByText(/optional/)).toBeNull();
    expect(screen.queryByText(/Skip this/)).toBeNull();
    expect(run.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText("Choose your CV: there are no matches to rank without one.")).toBeTruthy();
    await user.click(run);
    expect(requests()).toEqual(["GET /v1/ai-run"]);

    await user.upload(screen.getByLabelText(/Choose a file/), pickFile());
    expect(run.getAttribute("aria-disabled")).toBeNull();
    expect(screen.queryByText("Choose your CV: there are no matches to rank without one.")).toBeNull();
    await user.click(run);
    await waitFor(() => {
      expect(requests()).toContain("POST /v1/ai-run");
    });
    expect(requests()).toContain("POST /v1/ai-run/cv");
  });

  it("with no matches and an unfinished profile the not-yet card shows its conditions and there is no upload", async () => {
    renderPage("noMatchesNotYet");
    const card = await screen.findByTestId("ai-run-card-notYet");
    expect(
      within(card)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["Set up your profile and preferences."]);
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();
    expect(screen.queryByLabelText(/Choose a file/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Run this month's AI ranking" })).toBeNull();
  });

  it("with no matches and consent not current the consent card shows and the run is blocked on it", async () => {
    const user = userEvent.setup();
    renderPage("noMatches");
    await screen.findByTestId("ai-run-upload");
    await apiClient.request("/v1/ai-run/consent", "delete");
    await act(() => client.invalidateQueries());
    expect(await screen.findByTestId("ai-run-consent")).toBeTruthy();
    calls = [];
    const run = screen.getByRole("button", { name: "Run this month's AI ranking" });
    expect(run.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText("Tick the consent above to run.")).toBeTruthy();
    await user.upload(screen.getByLabelText(/Choose a file/), pickFile());
    await user.click(run);
    expect(requests().filter((entry) => entry !== "GET /v1/ai-run")).toEqual([]);
  });

  it("the drop zone is the file control: the real input behind it, reachable, and replaced by the name once chosen", async () => {
    const user = userEvent.setup();
    renderPage("available");
    const input = await screen.findByLabelText<HTMLInputElement>(/Choose a file or drop it here/);
    expect(input.type).toBe("file");
    expect(input.className).toContain("sr-only");
    expect(screen.queryByText("Choose file")).toBeNull();
    expect(screen.queryByTestId("ai-run-file-name")).toBeNull();
    for (let i = 0; i < 10 && document.activeElement !== input; i += 1) await user.tab(); // keyboard reaches it
    expect(document.activeElement).toBe(input);

    await user.upload(input, pickFile());
    expect(screen.getByTestId("ai-run-file-name").textContent).toBe("cv.pdf");
    expect(screen.queryByText("Choose a file or drop it here")).toBeNull();
    expect(screen.queryByLabelText(/Choose a file or drop it here/)).toBeNull(); // no control nobody sees

    await user.click(screen.getByRole("button", { name: "Remove file" }));
    expect(screen.queryByTestId("ai-run-file-name")).toBeNull();
    const fresh = screen.getByLabelText<HTMLInputElement>(/Choose a file or drop it here/);
    expect(fresh.value).toBe("");
    expect(document.activeElement).toBe(fresh);
  });

  it("refuses a file over 5 MB or of another type before any request", async () => {
    const user = userEvent.setup({ applyAccept: false });
    renderPage("available");
    const input = await screen.findByLabelText(/Choose a file/);
    const big = pickFile("big.pdf");
    Object.defineProperty(big, "size", { value: 5 * 1024 * 1024 + 1 });
    await user.upload(input, big);
    expect((await screen.findByRole("alert")).textContent).toBe("That file is over 5 MB. Choose a smaller one.");
    await user.upload(input, pickFile("cv.exe"));
    expect((await screen.findByRole("alert")).textContent).toBe("Use a PDF, DOCX or TXT file.");
    expect(requests()).toEqual(["GET /v1/ai-run"]);
  });

  it("a CV that can't be read shows the unreadable card, the run is not started, and Try again brings the upload back", async () => {
    const user = userEvent.setup();
    renderPage("available");
    await user.upload(await screen.findByLabelText(/Choose a file/), pickFile("scanned.pdf"));
    await user.click(screen.getByRole("button", { name: "Run this month's AI ranking" }));
    const card = await screen.findByTestId("ai-run-card-unreadable");
    expect(card.textContent).toContain("We couldn't read your CV");
    expect(requests()).not.toContain("POST /v1/ai-run");
    expect(screen.queryByTestId("ai-run-upload")).toBeNull();

    await user.click(within(card).getByRole("button", { name: "Try again" }));
    expect(await screen.findByTestId("ai-run-upload")).toBeTruthy();
  });

  it("follows the ranking by polling with backoff, stops at done, and shows both lists with their sources", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    renderPage("available");
    await user.click(await screen.findByRole("button", { name: "Run this month's AI ranking" }));
    await screen.findByTestId("ai-run-card-running");

    const polls = (): number => calls.filter((call) => call.path === "/v1/ai-run/{id}").length;
    await act(() => vi.advanceTimersByTimeAsync(3100));
    await act(() => vi.advanceTimersByTimeAsync(4600));
    await screen.findByRole("heading", { name: "Results" });
    const settled = polls();
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(polls()).toBe(settled);

    const regular = screen.getByTestId("ai-run-regular");
    const ai = screen.getByTestId("ai-run-ai");
    expect(within(regular).getAllByRole("listitem")).toHaveLength(4);
    expect(within(regular).getAllByText(/ · score \d+$/)).toHaveLength(4);
    expect(within(ai).getByText("Made by AI")).toBeTruthy();
    expect(within(ai).getAllByText(/^Why: /)).toHaveLength(3);
    // A job the model left out comes last, with a note instead of a reason (v1-10).
    const last = within(ai).getAllByRole("listitem").at(-1);
    if (!last) throw new Error("the AI list is empty");
    expect(within(last).getByText("Not ranked by the AI")).toBeTruthy();
    expect(within(last).queryByText(/^Why: /)).toBeNull();
    expect(within(ai).getAllByText("Not ranked by the AI")).toHaveLength(1);
    expect(within(ai).getAllByText(/^Concern: /).length).toBeGreaterThan(0);
    // Every job shows its source (AGENTS.md: always disclose the source), in both lists.
    expect(within(regular).getAllByTestId("source-tag")).toHaveLength(4);
    expect(within(ai).getAllByTestId("source-tag")).toHaveLength(4);
    // The score is the regular list's only.
    expect(within(ai).queryByText(/score/)).toBeNull();
  });
});

describe("the running card never outlives the ranking (FR-008)", () => {
  /** A state read that keeps answering "running" (a read that lags, or one already in flight) while it is set. */
  const pin = async (): Promise<void> => {
    pinnedState = await apiClient.request("/v1/ai-run", "get");
  };

  async function startRun(user: ReturnType<typeof userEvent.setup>): Promise<void> {
    renderPage("available");
    await user.click(await screen.findByRole("button", { name: "Run this month's AI ranking" }));
    await screen.findByTestId("ai-run-card-running");
  }

  it("(b) the state read after the ranking ended still says running: the results show, the running card does not", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    await startRun(user);
    await pin();

    await act(() => vi.advanceTimersByTimeAsync(3100));
    await act(() => vi.advanceTimersByTimeAsync(4600));
    await act(() => vi.advanceTimersByTimeAsync(3000)); // the Finished hold and the fade
    await screen.findByRole("heading", { name: "Results" });
    expect(screen.queryByTestId("ai-run-card-running")).toBeNull();
  });

  it("(b) the state is read again until it agrees, and then shows the used card", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    await startRun(user);
    await pin();
    await act(() => vi.advanceTimersByTimeAsync(8000));
    pinnedState = undefined; // the server catches up
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(await screen.findByTestId("ai-run-card-used")).toBeTruthy();
    expect(screen.queryByTestId("ai-run-card-running")).toBeNull();
  });

  it("(a) a start refused with 'running' (a second tab started the run) follows that ranking, and its card goes with it", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    renderPage("available");
    const run = await screen.findByRole("button", { name: "Run this month's AI ranking" });
    await apiClient.request("/v1/ai-run", "post"); // the other tab
    await user.click(run);
    await screen.findByTestId("ai-run-card-running");

    await act(() => vi.advanceTimersByTimeAsync(3100));
    await act(() => vi.advanceTimersByTimeAsync(4600));
    await act(() => vi.advanceTimersByTimeAsync(3000));
    await screen.findByRole("heading", { name: "Results" });
    expect(screen.queryByTestId("ai-run-card-running")).toBeNull();
  });
});

describe("the vote", () => {
  it("sends the chosen vote, marks it pressed, and can be changed", async () => {
    const user = userEvent.setup();
    renderPage("used");
    const group = await screen.findByRole("group", { name: "Which ranking is better for you?" });
    const button = (name: string) => within(group).getByRole("button", { name });
    expect(
      within(group)
        .getAllByRole("button")
        .map((b) => b.getAttribute("aria-pressed")),
    ).toEqual(["false", "false", "false"]);

    await user.click(button("AI"));
    await waitFor(() => {
      expect(button("AI").getAttribute("aria-pressed")).toBe("true");
    });
    await user.click(button("About the same"));
    await waitFor(() => {
      expect(button("About the same").getAttribute("aria-pressed")).toBe("true");
    });
    expect(button("AI").getAttribute("aria-pressed")).toBe("false");
    const votes = calls.filter((call) => call.path === "/v1/ai-run/{id}/vote").map((call) => call.body);
    expect(votes).toEqual([{ vote: "ai" }, { vote: "same" }]);

    await user.click(button("About the same"));
    expect(calls.filter((call) => call.path === "/v1/ai-run/{id}/vote")).toHaveLength(2);
  });
});

describe("a vote that fails", () => {
  it("says so, and the vote stays unmarked", async () => {
    const user = userEvent.setup();
    renderPage("used");
    failVotes = true;
    const group = await screen.findByRole("group", { name: "Which ranking is better for you?" });
    await user.click(within(group).getByRole("button", { name: "AI" }));
    expect((await screen.findByRole("alert")).textContent).toBe("We couldn't save your vote. Try again.");
    expect(within(group).getByRole("button", { name: "AI" }).getAttribute("aria-pressed")).toBe("false");
  });
});

describe("contact details stay on the device", () => {
  async function runWithCv(user: ReturnType<typeof userEvent.setup>): Promise<void> {
    renderPage("available");
    const file = new File(["%PDF stand-in"], "cv.pdf", { type: "application/pdf" });
    await user.upload(await screen.findByLabelText(/Choose a file/), file);
    await user.click(screen.getByRole("button", { name: "Run this month's AI ranking" }));
    await screen.findByTestId("ai-run-card-running");
    // The card shows while the CV is still being read: the start request is part of the run, so it is awaited here.
    await waitFor(() => {
      expect(requests()).toContain("POST /v1/ai-run");
    });
  }

  it("goes into the encrypted store, and the stored record holds none of it in plain text", async () => {
    await runWithCv(userEvent.setup());
    await waitFor(() => {
      expect(stored.has("contact")).toBe(true);
    });
    expect((stored.get("key") as CryptoKey).extractable).toBe(false);
    const sealed = stored.get("contact") as { data: ArrayBuffer };
    const bytes = new TextDecoder("latin1").decode(sealed.data);
    expect(bytes).not.toContain(MOCK_AI_RUN_CONTACT.email);
    expect(bytes).not.toContain(MOCK_AI_RUN_CONTACT.name);
  });

  it("is never sent back: no request after the CV's own answer carries any of it", async () => {
    await runWithCv(userEvent.setup());
    const after = calls.slice(calls.findIndex((call) => call.path === "/v1/ai-run/cv") + 1);
    expect(after.length).toBeGreaterThan(0);
    const secrets = [
      MOCK_AI_RUN_CONTACT.name,
      MOCK_AI_RUN_CONTACT.email,
      MOCK_AI_RUN_CONTACT.phone,
      MOCK_AI_RUN_CONTACT.city,
      ...MOCK_AI_RUN_CONTACT.links,
    ];
    for (const call of after) {
      // The path, the method and the whole init (query, path params, headers, body): the contact must be in none of it.
      const sent = JSON.stringify([call.path, call.method, call.init ?? null]);
      for (const secret of secrets) expect(sent).not.toContain(secret);
    }
    // And the run start has no body at all.
    expect(after.find((call) => call.path === "/v1/ai-run" && call.method === "post")?.body).toBeUndefined();
  });

  it("is not kept in the query cache or the mutation cache", async () => {
    await runWithCv(userEvent.setup());
    const held = JSON.stringify([
      client
        .getQueryCache()
        .getAll()
        .map((query) => query.state.data),
      client
        .getMutationCache()
        .getAll()
        .map((mutation) => mutation.state.data),
    ]);
    expect(held).not.toContain(MOCK_AI_RUN_CONTACT.email);
  });
});

describe("the page's three headings are not steps", () => {
  it.each([
    ["en", en],
    ["es", es],
    ["pt", pt],
  ])("%s: no numbers, and the consent heading has no 'first time only'", (_locale, strings) => {
    for (const heading of [
      strings.consent.heading,
      strings.upload.heading,
      strings.upload.headingRequired,
      strings.results.heading,
    ]) {
      expect(heading).not.toMatch(/^\d\. /);
    }
    expect(strings.consent.heading).not.toContain("(");
  });
});
