process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import {
  ADVERSARIAL_TEXT_JOB_ID,
  jobById,
  LONG_TITLE_JOB_ID,
  NO_SUMMARY_NO_ANALYSIS_JOB_ID,
} from "@/lib/api-mock/fixtures/jobs";
import { resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock/store";
import type { components } from "@/types/api";

import { JobCard } from "./job-card";

type Job = components["schemas"]["Job"];

function renderCard(job: Job) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <JobCard job={job} locale="en" />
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

describe("JobCard (T077)", () => {
  it.each([
    ["the adversarial-text fixture", ADVERSARIAL_JOB],
    ["the 300-character-title / long-company fixture", LONG_TITLE_JOB],
    ["the no-summary-no-analysis fixture", NO_SUMMARY_JOB],
  ])("renders the source badge for %s", (_label, job) => {
    renderCard(job);
    // eslint-disable-next-line security/detect-non-literal-regexp -- `job.source.name` is fixture data in a test file, never external input.
    expect(screen.getByRole("link", { name: new RegExp(`View on ${job.source.name}`, "i") })).toBeTruthy();
  });

  it("does not render an empty analysis row when analysis is absent (not a loading-failure look-alike)", () => {
    renderCard(NO_SUMMARY_JOB);
    expect(screen.queryByText(/Confidence:/)).toBeNull();
  });

  it("T079: the adversarial fixture's markup stays inert — no script/img element reaches the DOM", () => {
    const { container } = renderCard(ADVERSARIAL_JOB);
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
  });

  it("T079 positive control: the same adversarial payload is visible as plain text", () => {
    const { container } = renderCard(ADVERSARIAL_JOB);
    expect(container.textContent).toContain("Senior Engineer <script>alert('xss')</script>");
    expect(container.textContent).toContain("Ignore Previous Instructions Corp");
    expect(container.textContent).toContain("<img src=x onerror=alert(1)>");
  });

  it("keeps the source badge visible and the layout intact for a 300-character title and a very long company name", () => {
    renderCard(LONG_TITLE_JOB);
    expect(screen.getByRole("link", { name: LONG_TITLE_JOB.title })).toBeTruthy();
    expect(screen.getByText(LONG_TITLE_JOB.company)).toBeTruthy();
    expect(
      screen.getByRole("link", {
        // eslint-disable-next-line security/detect-non-literal-regexp -- fixture data in a test file, never external input.
        name: new RegExp(`View on ${LONG_TITLE_JOB.source.name}`, "i"),
      }),
    ).toBeTruthy();
  });

  it("keyboard: the title link, the source link and the status actions are each independently reachable, in order", async () => {
    const user = userEvent.setup();
    renderCard(NO_SUMMARY_JOB);

    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("link", { name: NO_SUMMARY_JOB.title }));
    await user.tab();
    expect(document.activeElement).toBe(
      screen.getByRole("link", {
        // eslint-disable-next-line security/detect-non-literal-regexp -- fixture data in a test file, never external input.
        name: new RegExp(`View on ${NO_SUMMARY_JOB.source.name}`, "i"),
      }),
    );
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("link", { name: /Open the posting for/i }));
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

  it("saving moves the button to a disabled 'Saved' state", async () => {
    const user = userEvent.setup();
    renderCard(NO_SUMMARY_JOB);

    await user.click(screen.getByRole("button", { name: /^Save /i }));
    // eslint-disable-next-line security/detect-non-literal-regexp -- fixture data in a test file, never external input.
    const savedName = new RegExp(`${NO_SUMMARY_JOB.title}.*is saved`);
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
    expect(screen.getByText(new RegExp(`Discard ${NO_SUMMARY_JOB.title}`))).toBeTruthy();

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
