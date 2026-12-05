process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import type { ApplicationEntry } from "@/components/app/applications/types";
import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock/store";

import { ApplicationList } from "./application-list";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

function renderList(applications: ApplicationEntry[]) {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <ApplicationList applications={applications} locale="en" />
    </QueryClientProvider>,
  );
}

describe("ApplicationList (T083)", () => {
  it("hides empty groups entirely — no heading for a status with no applications", () => {
    const job = at(jobRecords, 30).job;
    renderList([{ job, status: "saved" }]);

    expect(screen.getByRole("heading", { level: 2, name: /saved/i })).toBeTruthy();
    expect(screen.queryByRole("heading", { level: 2, name: /applied/i })).toBeNull();
    expect(screen.queryByRole("heading", { level: 2, name: /interview/i })).toBeNull();
    expect(screen.queryByRole("heading", { level: 2, name: /offer/i })).toBeNull();
    expect(screen.queryByRole("heading", { level: 2, name: /closed/i })).toBeNull();
  });

  it("groups are real headings in the shared status order, each with a count", () => {
    const applications: ApplicationEntry[] = [
      { job: at(jobRecords, 31).job, status: "offer" },
      { job: at(jobRecords, 32).job, status: "saved" },
      { job: at(jobRecords, 33).job, status: "saved" },
    ];
    renderList(applications);

    const headings = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
    // Shared order (saved, applied, interview, offer, closed), not insertion order.
    expect(headings).toEqual(["Saved2", "Offer1"]);
  });

  it("renders the design's rows and the status move menu for every application", () => {
    const job = at(jobRecords, 34).job;
    renderList([{ job, status: "saved" }]);

    expect(screen.getByRole("article")).toBeTruthy();
    expect(screen.getByRole("button", { name: /^saved\./i })).toBeTruthy();
  });

  it("draws 'Company · score N' under the title and discloses the source on every row", () => {
    const apps: ApplicationEntry[] = [
      { job: at(jobRecords, 35).job, status: "saved" },
      { job: at(jobRecords, 36).job, status: "applied" },
    ];
    renderList(apps);
    for (const entry of apps) {
      expect(screen.getByText(`${entry.job.company} · score ${String(entry.job.analysis?.score)}`)).toBeTruthy();
    }
    expect(screen.getAllByTestId("source-tag")).toHaveLength(apps.length);
  });
});
