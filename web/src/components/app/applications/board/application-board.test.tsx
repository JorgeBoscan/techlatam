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
    expect(headings).toEqual(["Saved0", "Applied0", "Interview0", "Offer0", "Closed0"]);
  });

  it("shows an empty column with its name and the design's 'Drag a job here' tile, not a collapsed column", () => {
    renderBoard([]);
    expect(screen.getAllByText("Drag a job here")).toHaveLength(5);
  });

  it("puts each application under its own status column, with a count matching the rendered cards", () => {
    const applications = entries(6); // one per status, rejected and discarded together in Closed, by construction above
    renderBoard(applications);

    for (const entry of applications) {
      expect(screen.getByRole("link", { name: entry.job.title })).toBeTruthy();
    }
    // 1 application per column.
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent.replace(/^\D+/, ""))).toEqual([
      "1",
      "1",
      "1",
      "1",
      "2",
    ]);
  });

  it("has no drag handler or drag affordance anywhere on the board", () => {
    const { container } = renderBoard(entries(5));
    expect(container.querySelector("[draggable]")).toBeNull();
  });

  it("recomputes a column's count from the rendered set when the applications prop changes (a move)", () => {
    const [first] = entries(1);
    if (!first) throw new Error("expected at least one entry");
    const { rerender } = renderBoard([first]);
    expect(screen.getByRole("heading", { name: /^Saved/ }).textContent).toBe("Saved1");

    const client = new QueryClient();
    rerender(
      <QueryClientProvider client={client}>
        <ApplicationBoard applications={[{ ...first, status: "interview" }]} locale="en" />
      </QueryClientProvider>,
    );

    const savedColumn = screen.getByRole("heading", { name: /^Saved/ }).closest("section");
    expect(savedColumn?.querySelector("h2")?.textContent).toBe("Saved0");
    const interviewColumn = screen.getByRole("heading", { name: /^Interview/ }).closest("section");
    expect(interviewColumn?.querySelector("h2")?.textContent).toBe("Interview1");
  });

  it("discloses the source of every card (AGENTS.md: always disclose the source)", () => {
    const apps = entries(5);
    renderBoard(apps);
    // WP07's SourceTag (a name, not a link: the card's title already opens the job), one per card.
    const tags = screen.getAllByTestId("source-tag").map((tag) => tag.textContent);
    expect(tags).toHaveLength(apps.length);
    for (const entry of apps) {
      expect(tags.some((tag) => tag.includes(entry.job.source.attribution))).toBe(true);
    }
  });

  it("draws the design's mini card: title link, company, a 'Score N' chip and the status menu", () => {
    const [first] = entries(1);
    if (!first) throw new Error("expected at least one entry");
    renderBoard([first]);
    const card = screen.getByRole("article");
    expect(card.textContent).toContain(first.job.company);
    expect(card.textContent).toContain(`Score ${String(first.job.analysis?.score)}`);
    expect(screen.getByRole("button", { name: /^Saved\./ })).toBeTruthy();
  });
});
