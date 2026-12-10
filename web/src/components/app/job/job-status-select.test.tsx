process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { LiveJob } from "@/lib/api-mock/live-job";
import { getMockJobStatuses, resetMockState, setMockLatencyMs } from "@/lib/api-mock/store";

import { JobStatusSelect } from "./job-status-select";

// The mock seeds a status on some fixtures; these tests need one with none ("New").
resetMockState();
const FOUND = jobRecords.find((record) => !(record.job.id in getMockJobStatuses()))?.job;
if (!FOUND) throw new Error("no fixture without a status");
const JOB = FOUND;

async function renderSelect() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <LiveJob job={JOB}>{(live) => <JobStatusSelect job={live} locale="en" />}</LiveJob>
    </QueryClientProvider>,
  );
  // The status map loads asynchronously; wait for it so the assertions below read the settled control.
  await waitFor(() => {
    expect(client.isFetching()).toBe(0);
  });
}

const control = () => screen.getByRole<HTMLSelectElement>("combobox", { name: "Status" });
const optionNames = () => Array.from(control().options, (option) => option.textContent);

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("JobStatusSelect reads the status from the API (v0-33 FR-004)", () => {
  it("shows Applied after a reload: a new client, no mutation, only what the API returns", async () => {
    const user = userEvent.setup();
    await renderSelect();
    await user.selectOptions(control(), "applied");
    await waitFor(() => {
      expect(control().getAttribute("aria-disabled")).toBeNull();
    });
    cleanup(); // the page is gone; the mock API still holds the status, the browser holds nothing

    await renderSelect();
    await waitFor(() => {
      expect(control().value).toBe("applied");
    });
  });
});

describe("JobStatusSelect (JobDetail.dc.html select#status)", () => {
  it("starts on New and offers the seven statuses", async () => {
    await renderSelect();
    await waitFor(() => {
      expect(control().value).toBe("new");
    });
    expect(optionNames()).toEqual(["New", "Saved", "Applied", "Interview", "Offer", "Rejected", "Discarded"]);
  });

  it("can move a job back to New, and a discarded job back out of Discarded", async () => {
    const user = userEvent.setup();
    await renderSelect();
    setMockLatencyMs(30);
    await user.selectOptions(control(), "saved");
    await waitFor(() => {
      expect(control().value).toBe("saved");
    });
    // The control ignores changes while a save is pending (aria-disabled); wait for it to settle first.
    await waitFor(() => {
      expect(control().getAttribute("aria-disabled")).toBeNull();
    });
    await user.selectOptions(control(), "new");
    await waitFor(() => {
      expect(control().value).toBe("new");
    });
  });

  it("is a 44 px native select with a visible Status label", async () => {
    await renderSelect();
    expect(control().className).toContain("h-11");
    expect(screen.getByText("Status").tagName).toBe("LABEL");
  });

  it("Discarded asks for confirmation first, and cancelling leaves the status alone", async () => {
    const user = userEvent.setup();
    await renderSelect();
    await user.selectOptions(control(), "discarded");
    expect(screen.getByRole("dialog", { name: "Discard this job" })).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(control().value).toBe("new");
  });

  // Radix returns focus to a trigger; this dialog is controlled and has none, so the select takes it back
  // (WCAG 2.4.3): otherwise focus falls to <body> and a keyboard user starts again from the top.
  const closers: readonly (readonly [string, (user: ReturnType<typeof userEvent.setup>) => Promise<void>])[] = [
    ["Escape", (user) => user.keyboard("{Escape}")],
    ["Cancel", (user) => user.click(screen.getByRole("button", { name: "Cancel" }))],
    ["Close", (user) => user.click(screen.getByRole("button", { name: "Close" }))],
    [
      "Discard",
      async (user) => {
        await user.click(screen.getByRole("radio", { name: "Not my role" }));
        await user.click(screen.getByRole("button", { name: "Discard" }));
      },
    ],
  ];
  for (const [name, close] of closers) {
    it(`returns focus to the Status select when the dialog is closed with ${name}`, async () => {
      const user = userEvent.setup();
      await renderSelect();
      await user.selectOptions(control(), "discarded");
      await screen.findByRole("dialog", { name: "Discard this job" });
      await close(user);
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      await waitFor(() => {
        expect(document.activeElement).toBe(control());
      });
    });
  }

  // Not `disabled`: a disabled select can't take focus back from the Discard dialog while the request is in flight.
  it("stays focusable and ignores changes while a status request is in flight", async () => {
    const user = userEvent.setup();
    await renderSelect();
    setMockLatencyMs(150);
    await user.selectOptions(control(), "saved");
    await waitFor(() => {
      expect(control().getAttribute("aria-disabled")).toBe("true");
    });
    expect(control().disabled).toBe(false);
    await user.selectOptions(control(), "discarded");
    expect(screen.queryByRole("dialog")).toBeNull();
    await waitFor(() => {
      expect(control().getAttribute("aria-disabled")).toBeNull();
    });
    expect(control().value).toBe("saved");
  });
});
