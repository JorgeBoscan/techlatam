process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { APPLICATION_STATUS_ORDER } from "@/components/app/applications/status";
import type { ApplicationEntry } from "@/components/app/applications/types";
import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock/store";

import { ApplicationBoard } from "./application-board";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

function entries(count: number): ApplicationEntry[] {
  return Array.from({ length: count }, (_, i) => ({
    job: at(jobRecords, 20 + i).job,
    status: APPLICATION_STATUS_ORDER[i % APPLICATION_STATUS_ORDER.length] ?? "saved",
  }));
}

function renderBoard(applications: ApplicationEntry[]) {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <ApplicationBoard applications={applications} locale="en" />
    </QueryClientProvider>,
  );
}

describe("ApplicationBoard (T082)", () => {
  it("renders all five status columns as real headings, in the shared order", () => {
    renderBoard([]);
    const headings = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
    expect(headings).toEqual([
      "Saved0 applications",
      "Applied0 applications",
      "Interview0 applications",
      "Offer0 applications",
      "Closed0 applications",
    ]);
  });

  it("shows an empty column with its name and an empty indication, not a collapsed column", () => {
    renderBoard([]);
    expect(screen.getAllByText("Nothing in this status")).toHaveLength(5);
  });

  it("puts each application under its own status column, with a count matching the rendered cards", () => {
    const applications = entries(5); // one per status, by construction above
    renderBoard(applications);

    for (const entry of applications) {
      expect(screen.getByRole("link", { name: entry.job.title })).toBeTruthy();
    }
    // 1 application per column: "1 applications" (no pluralisation — see `i18n/dictionaries.ts`'s own comment).
    expect(screen.getAllByText("1 applications")).toHaveLength(5);
  });

  it("has no drag handler or drag affordance anywhere on the board", () => {
    const { container } = renderBoard(entries(5));
    expect(container.querySelector("[draggable]")).toBeNull();
  });

  it("recomputes a column's count from the rendered set when the applications prop changes (a move)", () => {
    const [first] = entries(1);
    if (!first) throw new Error("expected at least one entry");
    const { rerender } = renderBoard([first]);
    expect(screen.getByText("1 applications")).toBeTruthy();

    const client = new QueryClient();
    rerender(
      <QueryClientProvider client={client}>
        <ApplicationBoard applications={[{ ...first, status: "interview" }]} locale="en" />
      </QueryClientProvider>,
    );

    const savedColumn = screen.getByRole("heading", { name: /^Saved/ }).closest("section");
    expect(savedColumn?.textContent).toContain("0 applications");
    const interviewColumn = screen.getByRole("heading", { name: /^Interview/ }).closest("section");
    expect(interviewColumn?.textContent).toContain("1 applications");
  });
});
