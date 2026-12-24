process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import type { Locale } from "@/i18n/locales";
import {
  ADVERSARIAL_TEXT_JOB_ID,
  jobById,
  LONG_TITLE_JOB_ID,
  NO_SUMMARY_NO_ANALYSIS_JOB_ID,
} from "@/lib/api-mock/fixtures/jobs";
import { LiveJob } from "@/lib/api-mock/live-job";
import { resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock/store";
import type { components } from "@/types/api";

import { JobCard } from "./job-card";

type Job = components["schemas"]["Job"];

// Every card's client, so afterEach can wait for the status request a test started (see there).
const clients: QueryClient[] = [];

function renderCard(job: Job, phone = false, locale: Locale = "en") {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  clients.push(client);
  return render(
    <QueryClientProvider client={client}>
      <LiveJob job={job}>{(live) => <JobCard job={live} locale={locale} phone={phone} />}</LiveJob>
    </QueryClientProvider>,
  );
}

function fixture(id: string): Job {
  const record = jobById(id);
  if (!record) throw new Error(`fixture ${id} not found`);
  return record.job;
}

const ADVERSARIAL_JOB = fixture(ADVERSARIAL_TEXT_JOB_ID);
const LONG_TITLE_JOB = fixture(LONG_TITLE_JOB_ID);
const NO_SUMMARY_JOB = fixture(NO_SUMMARY_NO_ANALYSIS_JOB_ID);

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

// A Save click is "done" for the test as soon as the button shows Saved, but the PATCH reaches the mock a moment later,
// after the test has ended. Under load that moment lands in the NEXT test, after its resetMockState(), so the next
// card starts as Saved and its "Save" button is gone (the keyboard and discard tests failed this way). Waiting for
// every mutation of the test to settle keeps each test's requests inside the test.
afterEach(async () => {
  const started = clients.splice(0);
  await waitFor(() => {
    expect(started.reduce((n, client) => n + client.isMutating(), 0)).toBe(0);
  });
});

describe("JobCard (T077)", () => {
  it.each([
    ["the adversarial-text fixture", ADVERSARIAL_JOB],
    ["the 300-character-title / long-company fixture", LONG_TITLE_JOB],
    ["the no-summary-no-analysis fixture", NO_SUMMARY_JOB],
  ])("shows the source tag for %s: its attribution and when it was checked", (_label, job) => {
    renderCard(job);
    const tag = screen.getByTestId("source-tag");
    expect(tag.textContent).toContain(job.source.attribution);
    if (job.source.type !== "user_added") expect(tag.textContent).toMatch(/checked \d+ (min|h|d) ago$/);
  });

  it("a card with no source tag fails: the tag is the only place the source shows on the card", () => {
    const { container } = renderCard(NO_SUMMARY_JOB);
    // The positive control above reads the tag by test id; this reads the same fact from the card itself, so a card
    // that dropped `SourceTag` (mutation: remove it from job-card.tsx) fails both, not one.
    expect(container.textContent).toContain(NO_SUMMARY_JOB.source.attribution);
    expect(container.querySelectorAll("[data-testid='source-tag']")).toHaveLength(1);
  });

  it("the phone card carries the source tag too, as the attribution alone", () => {
    renderCard(ADVERSARIAL_JOB, true);
    expect(ADVERSARIAL_JOB.source.type).not.toBe("user_added");
    expect(screen.getByTestId("source-tag").textContent).toBe(ADVERSARIAL_JOB.source.attribution);
  });

  it("the phone card has no Open posting link: the title opens the job, Save and Discard are icon buttons", () => {
    renderCard(NO_SUMMARY_JOB, true);
    expect(screen.queryByRole("link", { name: /open (the )?posting/i })).toBeNull();
    // eslint-disable-next-line security/detect-non-literal-regexp -- fixture data in a test file, never external input.
    expect(screen.getByRole("link", { name: new RegExp(NO_SUMMARY_JOB.title) }).getAttribute("href")).toContain(
      "/jobs?id=",
    );
    expect(screen.getByRole("button", { name: /^Save /i })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Discard /i })).toBeTruthy();
  });

  it("does not render an empty analysis row when analysis is absent (not a loading-failure look-alike)", () => {
    renderCard(NO_SUMMARY_JOB);
    expect(screen.queryByText(/Confidence:/)).toBeNull();
  });

  it.each([
    ["en", "Why: ", "Confidence: "],
    ["es", "Por qué: ", "Confianza: "],
    ["pt", "Por quê: ", "Confiança: "],
  ] as const)(
    "desktop card (Today.dc.html): (%s) the explanation is prefixed '%s' and the ring says '%s…'",
    (locale, why, confidence) => {
      const job = fixture("00000000-0000-4000-8000-000000000006");
      renderCard(job, false, locale);
      expect(screen.getByText(`${why}${job.analysis?.why ?? ""}`).className).toContain("text-muted");
      expect(screen.getByText((text) => text.startsWith(confidence))).toBeTruthy();
    },
  );

  it("T079: the adversarial fixture's markup stays inert — no script/img element reaches the DOM", () => {
    const { container } = renderCard(ADVERSARIAL_JOB);
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
  });

  it("T079 positive control: the same adversarial payload is visible as plain text", () => {
    const { container } = renderCard(ADVERSARIAL_JOB);
    expect(container.textContent).toContain("Senior Engineer <script>alert('xss')</script>");
    expect(container.textContent).toContain("Ignore Previous Instructions Corp");
  });

  it("keeps the source tag visible and the layout intact for a 300-character title and a very long company name", () => {
    renderCard(LONG_TITLE_JOB);
    expect(screen.getByRole("link", { name: LONG_TITLE_JOB.title })).toBeTruthy();
    expect(screen.getByText(LONG_TITLE_JOB.company)).toBeTruthy();
    expect(screen.getByTestId("source-tag")).toBeTruthy();
  });

  it("keyboard: the title link, Open posting and the status actions are each independently reachable, in order", async () => {
    const user = userEvent.setup();
    renderCard(NO_SUMMARY_JOB);

    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("link", { name: NO_SUMMARY_JOB.title }));
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("link", { name: /^Open posting/i }));
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: /^Save /i }));
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: /^Discard /i }));
  });

  it("each status action's accessible name identifies its own job, not a bare 'Save' shared across cards", () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobCard job={LONG_TITLE_JOB} locale="en" />
        <JobCard job={NO_SUMMARY_JOB} locale="en" />
      </QueryClientProvider>,
    );

    // Two distinct accessible names, each naming its own job — this
    // query would throw "multiple elements found" if both buttons
    // shared one generic "Save" name instead.
    expect(
      screen.getByRole("button", { name: `Save ${LONG_TITLE_JOB.title} at ${LONG_TITLE_JOB.company}` }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: `Save ${NO_SUMMARY_JOB.title} at ${NO_SUMMARY_JOB.company}` }),
    ).toBeTruthy();
  });

  // WCAG 2.5.3 (Lighthouse `label-content-name-mismatch`): a control's accessible name starts with the text it shows.
  function expectNamesStartWithVisibleText(container: HTMLElement, label: string): number {
    const controls = [...container.querySelectorAll("a[aria-label], button[aria-label]")].filter((c) => c.textContent);
    for (const control of controls) {
      const visible = control.textContent.trim().replace(/…$/, "").toLowerCase();
      const name = (control.getAttribute("aria-label") ?? "").toLowerCase();
      expect(name.startsWith(visible), `${label}: "${name}" should start with "${visible}"`).toBe(true);
    }
    return controls.length;
  }

  it.each(["en", "es", "pt"] as const)(
    "%s: every text action's name starts with its visible text, saved too",
    async (locale) => {
      const user = userEvent.setup();
      const { container } = renderCard(NO_SUMMARY_JOB, false, locale);
      // Open posting, Save and Discard...
      expect(expectNamesStartWithVisibleText(container, "idle")).toBe(3);

      const save = container.querySelectorAll("button")[0];
      if (!save) throw new Error("no save button");
      const idleName = save.getAttribute("aria-label");
      await user.click(save);
      await waitFor(() => {
        expect(container.querySelectorAll("button")[0]?.getAttribute("aria-label")).not.toBe(idleName);
      });
      expect(expectNamesStartWithVisibleText(container, "saved")).toBe(3);
    },
  );

  it("saving moves the button to a disabled 'Saved' state", async () => {
    const user = userEvent.setup();
    renderCard(NO_SUMMARY_JOB);

    await user.click(screen.getByRole("button", { name: /^Save /i }));
    // eslint-disable-next-line security/detect-non-literal-regexp -- fixture data in a test file, never external input.
    const savedName = new RegExp(`^Saved: ${NO_SUMMARY_JOB.title}`);
    await waitFor(() => {
      expect(screen.getByRole("button", { name: savedName })).toBeTruthy();
    });
    expect(screen.getByRole<HTMLButtonElement>("button", { name: savedName }).disabled).toBe(true);
  });

  it("discarding opens a confirmation dialog following DiscardDialog.dc.html, and does not change status until confirmed", async () => {
    const user = userEvent.setup();
    renderCard(NO_SUMMARY_JOB);

    await user.click(screen.getByRole("button", { name: /^Discard /i }));
    expect(screen.getByRole("dialog", { name: "Discard this job" })).toBeTruthy();
    // eslint-disable-next-line security/detect-non-literal-regexp -- fixture data in a test file, never external input.
    expect(screen.getByText(new RegExp(`discarding ${NO_SUMMARY_JOB.title}`))).toBeTruthy();

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    // Status unaffected by cancelling: the save/discard buttons are both still enabled offers, not "Saved".
    expect(screen.getByRole<HTMLButtonElement>("button", { name: /^Save /i }).disabled).toBe(false);
  });

  it("a failed status change rolls back visibly, with an error message the user can see", async () => {
    const user = userEvent.setup();
    setMockRouteFailure("PATCH /v1/jobs/{id}/status", { status: 500 });
    renderCard(NO_SUMMARY_JOB);

    await user.click(screen.getByRole("button", { name: /^Save /i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeTruthy();
    });
    // Rolled back: the button is the enabled "Save" offer again, not stuck on "Saved".
    expect(screen.getByRole<HTMLButtonElement>("button", { name: /^Save /i }).disabled).toBe(false);
  });
});
