process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { apiClient } from "@/lib/api-client";
import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { getMockJobStatuses, resetMockState, setMockLatencyMs } from "@/lib/api-mock/store";
import type { components } from "@/types/api";

import { ApplicationStatusMenu } from "./application-status-menu";
import type { ApplicationStatus } from "./status";

type Job = components["schemas"]["Job"];

function renderMenu(job: Job, status: ApplicationStatus) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return {
    client,
    ...render(
      <QueryClientProvider client={client}>
        <ApplicationStatusMenu job={job} status={status} locale="en" />
      </QueryClientProvider>,
    ),
  };
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("ApplicationStatusMenu (T082)", () => {
  it("lists the five OTHER statuses, never the current one", async () => {
    const job = at(jobRecords, 13).job;
    renderMenu(job, "saved");
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: /saved/i }));

    expect(screen.getByRole("menuitem", { name: /move to applied/i })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /move to interview/i })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /move to offer/i })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /move to discarded/i })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: /move to saved/i })).toBeNull();
  });

  it("is fully keyboard-operable: Tab opens nothing, Enter opens the menu, arrows navigate, Enter selects", async () => {
    const job = at(jobRecords, 14).job;
    renderMenu(job, "saved");
    const user = userEvent.setup();

    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: /saved/i }));

    await user.keyboard("{Enter}");
    await screen.findByRole("menuitem", { name: /move to applied/i });

    // Radix focuses the first item ("move to applied") on open; one
    // ArrowDown moves the highlight to the second ("move to interview").
    await user.keyboard("{ArrowDown}");
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(getMockJobStatuses()[job.id]).toBe("interview");
    });
  });

  it("selecting a non-discarded status calls the mutation directly", async () => {
    const job = at(jobRecords, 15).job;
    renderMenu(job, "saved");
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: /saved/i }));
    await user.click(screen.getByRole("menuitem", { name: /move to interview/i }));

    await waitFor(() => {
      expect(getMockJobStatuses()[job.id]).toBe("interview");
    });
  });

  it("selecting 'discarded' opens the discard confirmation instead of moving immediately", async () => {
    const job = at(jobRecords, 16).job;
    renderMenu(job, "saved");
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: /saved/i }));
    await user.click(screen.getByRole("menuitem", { name: /move to discarded/i }));

    const dialog = await screen.findByRole("dialog");
    expect(dialog).toBeTruthy();
    // Not moved yet — the mock store's status map is untouched until confirmed.
    expect(getMockJobStatuses()[job.id]).toBeUndefined();

    // No reason: Discard keeps the dialog and the job as they are.
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(getMockJobStatuses()[job.id]).toBeUndefined();
    await user.click(screen.getByRole("radio", { name: "Not my role" }));
    await user.click(screen.getByRole("button", { name: "Discard" }));
    await waitFor(() => {
      expect(getMockJobStatuses()[job.id]).toBe("discarded");
    });
  });

  it("has no drag handler or drag affordance", () => {
    const job = at(jobRecords, 17).job;
    const { container } = renderMenu(job, "saved");
    expect(container.querySelector("[draggable]")).toBeNull();
  });

  it("after a move, the SAME card re-mounted in its new column (the board's real shape) takes focus (T082 edge case)", async () => {
    const job = at(jobRecords, 18).job;
    const { client, unmount } = renderMenu(job, "saved");
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: /saved/i }));
    await user.click(screen.getByRole("menuitem", { name: /move to interview/i }));
    await waitFor(() => {
      expect(getMockJobStatuses()[job.id]).toBe("interview");
    });

    // The board/list re-renders this job under a DIFFERENT column/group —
    // a different parent, so React unmounts the old card and mounts a new
    // one, never reusing the DOM node. This is that remount, simulated.
    unmount();
    render(
      <QueryClientProvider client={client}>
        <ApplicationStatusMenu job={job} status="interview" locale="en" />
      </QueryClientProvider>,
    );

    expect(document.activeElement).toBe(screen.getByRole("button", { name: /interview/i }));
  });

  it("sends the discard reason, and the chip reads 'Discarded: [reason]' from job.discard_reason", async () => {
    const job = at(jobRecords, 16).job;
    const user = userEvent.setup();
    renderMenu(job, "saved");
    await user.click(screen.getByRole("button", { name: /saved/i }));
    await user.click(screen.getByRole("menuitem", { name: /move to discarded/i }));
    await user.click(screen.getByRole("radio", { name: "Salary too low" }));
    await user.click(screen.getByRole("button", { name: "Discard" }));
    await waitFor(() => {
      expect(getMockJobStatuses()[job.id]).toBe("discarded");
    });
    const stored = await apiClient.request("/v1/jobs/{id}", "get", { params: { path: { id: job.id } } });
    expect(stored.discard_reason).toBe("salary");
    cleanup();
    renderMenu(stored, "discarded");
    expect(screen.getByRole("button", { name: /Discarded: Salary too low/ })).toBeTruthy();
    cleanup();
    renderMenu({ ...stored, discard_reason: "free text" }, "discarded");
    expect(screen.getByRole("button", { name: /^Discarded/ }).textContent).not.toContain(":");
  });
});
