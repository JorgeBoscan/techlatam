process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { jobRecords, NO_SUMMARY_NO_ANALYSIS_JOB_ID } from "@/lib/api-mock/fixtures/jobs";
import { LiveJob } from "@/lib/api-mock/live-job";
import { getMockJobStatuses, resetMockState, setMockLatencyMs } from "@/lib/api-mock/store";
import type { components } from "@/types/api";

import { JobDetailContent } from "./job-detail-content";

type Job = components["schemas"]["Job"];

// Fixtures: one job of each source type (never the three reserved hard fixtures, the first three), each with no
// status yet so the status buttons start enabled.
resetMockState();
const [ATS, BOARD, ADDED] = (["ats", "job_board", "user_added"] as const).map((type) => {
  const record = jobRecords
    .slice(3)
    .find((r) => r.job.source.type === type && r.job.summary && r.job.analysis && !(r.job.id in getMockJobStatuses()));
  if (!record) throw new Error(`no ${type} fixture`);
  return record.job;
}) as [Job, Job, Job];
const NO_SUMMARY = jobRecords.find((r) => r.job.id === NO_SUMMARY_NO_ANALYSIS_JOB_ID)?.job;
if (!NO_SUMMARY) throw new Error("fixture missing");

function stubViewport(phone: boolean): void {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: phone,
    media: query,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

function renderDetail(job: Job, phone: boolean) {
  stubViewport(phone);
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <LiveJob job={job}>{(live) => <JobDetailContent job={live} locale="en" />}</LiveJob>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("JobDetailContent on desktop (JobDetail.dc.html, tl-only-d)", () => {
  it("draws the back link, the header, both cards and the Apply kit, once each", () => {
    renderDetail(ATS, false);
    expect(screen.getByRole("link", { name: "Back to Today" }).getAttribute("href")).toBe("/en/today");
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(ATS.title);
    for (const name of ["From the posting", "Our analysis", "Apply kit"]) {
      expect(screen.getAllByRole("heading", { name })).toHaveLength(1);
    }
    expect(screen.getByRole("combobox", { name: "Status" })).toBeTruthy();
  });

  it("opens the posting in a new tab without leaking the opener, from the header and from the Apply kit", () => {
    renderDetail(ATS, false);
    for (const name of ["Open posting", "Open official posting"]) {
      const link = screen.getByRole("link", { name });
      expect(link.getAttribute("href")).toBe(ATS.source.url);
      expect(link.getAttribute("target")).toBe("_blank");
      expect(link.getAttribute("rel")).toBe("noopener noreferrer");
    }
  });

  it("links to the tailoring page for this job from the Apply kit, between the posting and Mark as applied", () => {
    renderDetail(ATS, false);
    const link = screen.getByRole("link", { name: "Tailor my CV for this job" });
    expect(link.getAttribute("href")).toBe(`/en/tailor?id=${encodeURIComponent(ATS.id)}`);
    expect(link.getAttribute("target")).toBeNull();
  });

  it("says techlatam never submits applications, and offers no way to apply on the user's behalf", () => {
    renderDetail(ATS, false);
    expect(screen.getByText(/techlatam never submits applications/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /submit|apply now|auto/i })).toBeNull();
  });

  it("marks the job as applied from the Apply kit", async () => {
    const user = userEvent.setup();
    renderDetail(ATS, false);
    await user.click(screen.getByRole("button", { name: "Mark as applied" }));
    await waitFor(() => {
      expect(getMockJobStatuses()[ATS.id]).toBe("applied");
    });
  });

  it("mounts no accordion and no phone bar", () => {
    const { container } = renderDetail(ATS, false);
    expect(container.querySelector("details")).toBeNull();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });
});

describe("JobDetailContent on a phone (JobDetail.dc.html, tl-only-p)", () => {
  it("draws the short back link, one h1, three accordions with Score breakdown open, and the bar", () => {
    const { container } = renderDetail(ATS, true);
    expect(screen.getByRole("link", { name: "Today" }).getAttribute("href")).toBe("/en/today");
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    const sections = Array.from(container.querySelectorAll("details"));
    expect(sections.map((section) => section.querySelector("summary")?.textContent)).toEqual([
      "Score breakdown",
      "From the posting",
      "Apply kit",
    ]);
    expect(sections.map((section) => section.open)).toEqual([true, false, false]);
    expect(screen.getByRole("link", { name: "Open posting" }).getAttribute("rel")).toBe("noopener noreferrer");
  });

  it("opens a closed accordion on a click of its title", async () => {
    const user = userEvent.setup();
    const { container } = renderDetail(ATS, true);
    const posting = container.querySelectorAll("details")[1];
    if (!posting) throw new Error("accordion missing");
    await user.click(within(posting).getByText("From the posting"));
    expect(posting.open).toBe(true);
  });

  it("Save sets the status to saved and then reads Saved", async () => {
    const user = userEvent.setup();
    renderDetail(ATS, true);
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => {
      expect(getMockJobStatuses()[ATS.id]).toBe("saved");
    });
    expect((await screen.findByRole<HTMLButtonElement>("button", { name: "Saved" })).disabled).toBe(true);
  });

  it("keeps the Status control (the render omits it) so every status stays reachable", () => {
    renderDetail(ATS, true);
    expect(screen.getByRole("combobox", { name: "Status" })).toBeTruthy();
  });
});

describe("label in name (maintainer ruling: an accessible name starts with the visible text)", () => {
  for (const phone of [false, true]) {
    it(`every link, button and summary on ${phone ? "a phone" : "desktop"} that has an aria-label starts it with its visible text`, () => {
      const { container } = renderDetail(ATS, phone);
      const controls = Array.from(container.querySelectorAll("a, button, summary"));
      expect(controls.length).toBeGreaterThanOrEqual(4);
      for (const control of controls) {
        const visible = control.textContent
          .replace(/^[←↗\s]+/, "")
          .trim()
          .toLowerCase();
        const label = control.getAttribute("aria-label")?.toLowerCase();
        if (visible && label) expect(label.startsWith(visible), `${visible} / ${label}`).toBe(true);
      }
    });
  }
});

describe("every job shown discloses its source (AGENTS.md, always disclose the source)", () => {
  for (const [label, job] of [
    ["an ATS job", ATS],
    ["a job-board job", BOARD],
    ["a job the user added (F18, shown to its owner only)", ADDED],
  ] as const) {
    for (const phone of [false, true]) {
      it(`${label} shows its name, attribution and retrieval date on ${phone ? "a phone" : "desktop"}`, () => {
        renderDetail(job, phone);
        const tag = screen.getByTestId("source-tag");
        expect(tag.textContent).toContain(job.source.name);
        // The credit is shown once: a board's own name, or an ATS's "via <Publisher>", is not repeated (v0-40).
        const { name, attribution } = job.source;
        if (attribution === `via ${name}`) expect(tag.textContent).toContain(`${job.company}'s job board`);
        else if (attribution !== name) expect(tag.textContent).toContain(attribution);
        expect(tag.textContent.split(name).length - 1).toBe(1);
        expect(tag.textContent).toMatch(/retrieved \w{3} \d{1,2}, 2026/);
        // Maintainer decision 2026-12-04: the phone drops the "Source:" prefix (and wraps); desktop keeps it.
        expect(tag.textContent.startsWith("Source: ")).toBe(!phone);
        expect(screen.getByRole("group", { name: "Source" })).toBe(tag);
      });
    }
  }

  it("a job with no summary and no analysis still shows its source, and draws neither card", () => {
    renderDetail(NO_SUMMARY, false);
    expect(screen.getByTestId("source-tag").textContent).toContain(NO_SUMMARY.source.name);
    expect(screen.queryByRole("heading", { name: "From the posting" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Our analysis" })).toBeNull();
  });

  for (const phone of [false, true]) {
    it(`the added job's own attribution reads 'Added by you' on ${phone ? "a phone" : "desktop"}`, () => {
      renderDetail(ADDED, phone);
      expect(screen.getByTestId("source-tag").textContent).toContain("Added by you");
    });
  }

  it("the source tag fills the content width on a phone and fits its text on desktop", () => {
    const tokens = () => screen.getByTestId("source-tag").className.split(" ");
    const { unmount } = renderDetail(BOARD, true);
    expect(tokens()).toContain("w-full");
    expect(tokens()).not.toContain("w-fit");
    unmount();
    renderDetail(BOARD, false);
    expect(tokens()).toContain("w-fit");
    expect(tokens()).not.toContain("w-full");
  });
});

describe("the phone/desktop switch is at 640 px (maintainer rule): phone at 640 and below, desktop from 641", () => {
  // A matchMedia that evaluates the page's own query against a window width, so the query string is what is tested.
  function stubWidth(width: number): void {
    vi.stubGlobal("matchMedia", (query: string) => {
      const max = /\(max-width:\s*(\d+)px\)/.exec(query)?.[1];
      return {
        matches: max !== undefined && width <= Number(max),
        media: query,
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
      };
    });
  }

  function renderAt(width: number) {
    stubWidth(width);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return render(
      <QueryClientProvider client={client}>
        <JobDetailContent job={ATS} locale="en" />
      </QueryClientProvider>,
    );
  }

  for (const [width, phone] of [
    [640, true],
    [641, false],
  ] as const) {
    it(`${String(width)} px draws the ${phone ? "phone" : "desktop"} layout`, () => {
      renderAt(width);
      expect(screen.queryByRole("heading", { name: "Our analysis" }) === null).toBe(phone);
    });
  }
});

describe("the phone accordions (JobDetail.dc.html, summary min-height 32)", () => {
  it("paints each summary above its content so the whole 44 px tap area is the summary's", () => {
    renderDetail(ATS, true);
    const summaries = document.querySelectorAll("summary");
    expect(summaries.length).toBeGreaterThan(0);
    for (const summary of summaries) expect(summary.className.split(" ")).toContain("relative");
  });

  it("'From the posting' has one top padding, the accordion's, not two", () => {
    renderDetail(ATS, true);
    const text = screen.getByText(ATS.summary ?? "");
    expect(text.className).not.toContain("pt-3");
  });
});
