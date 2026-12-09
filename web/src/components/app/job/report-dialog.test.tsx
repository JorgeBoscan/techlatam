process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { handleCreateReport, handleListAdminReports } from "@/lib/api-mock/reports";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock/store";

import { ReportJob } from "./report-dialog";

const JOB_ID = jobRecords[20]?.job.id ?? "";
const PROBLEMS = [
  ["Wrong location or eligibility", "location"],
  ["Wrong salary", "salary"],
  ["Wrong seniority", "seniority"],
  ["Wrong role", "role"],
  ["The job is closed", "closed"],
  ["Duplicate", "duplicate"],
  ["Other", "other"],
] as const;

function renderReport(goToList = vi.fn(), reportedAt?: string): { goToList: ReturnType<typeof vi.fn> } {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ReportJob jobId={JOB_ID} locale="en" goToList={goToList} reportedAt={reportedAt} />
    </QueryClientProvider>,
  );
  return { goToList };
}

/** What an admin would see for this job: the problem of the (only) group and how many reports it holds. */
function filed(): { problem: string; reports: number } | undefined {
  setMockRole("admin");
  const group = handleListAdminReports({ status: "open" }).groups.find((g) => g.job_id === JOB_ID);
  setMockRole("user");
  return group && { problem: group.problem, reports: group.reports };
}

async function openDialog(user: ReturnType<typeof userEvent.setup>): Promise<void> {
  await user.click(screen.getByRole("button", { name: "Report this job" }));
  await screen.findByRole("dialog", { name: "Report this job" });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("ReportJob (JobDetail.dc.html 'Something wrong?', ReportDialog.dc.html)", () => {
  it("draws the prompt, the button and the hint, and no dialog until the button is pressed", () => {
    renderReport();
    expect(screen.getByText("Something wrong?")).toBeTruthy();
    expect(screen.getByText("Wrong location, salary, seniority, role, closed or duplicate.")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("draws the dialog's title, intro, seven problems in order, the note and buttons, and no details field", async () => {
    const user = userEvent.setup();
    renderReport();
    await openDialog(user);
    expect(
      screen.getByText("Tell us what is wrong with this job. We keep a copy of what it looked like now."),
    ).toBeTruthy();
    expect(screen.getAllByRole("radio").map((radio) => radio.parentElement?.textContent)).toEqual(
      PROBLEMS.map(([label]) => label),
    );
    expect(screen.queryByLabelText("Details (optional)")).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(
      screen.getByText("Jobs reported as closed or not eligible disappear from your list right away."),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Close" })).toBeTruthy();
  });

  it("keeps Send report disabled until a problem is chosen", async () => {
    const user = userEvent.setup();
    renderReport();
    await openDialog(user);
    const send = screen.getByRole("button", { name: "Send report" });
    expect(send).toHaveProperty("disabled", true);
    await user.click(screen.getByRole("radio", { name: "Wrong salary" }));
    expect(send).toHaveProperty("disabled", false);
  });

  it.each(PROBLEMS)("sends %s as %s", async (label, value) => {
    const user = userEvent.setup();
    renderReport();
    await openDialog(user);
    await user.click(screen.getByRole("radio", { name: label }));
    await user.click(screen.getByRole("button", { name: "Send report" }));
    await waitFor(() => {
      expect(filed()).toEqual({ problem: value, reports: 1 });
    });
  });

  it("goes back to the list when the report hides the job", async () => {
    const user = userEvent.setup();
    const { goToList } = renderReport();
    await openDialog(user);
    await user.click(screen.getByRole("radio", { name: "The job is closed" }));
    await user.click(screen.getByRole("button", { name: "Send report" }));
    await waitFor(() => {
      expect(goToList).toHaveBeenCalledOnce();
    });
  });

  it("closes the dialog and confirms in place when the job stays", async () => {
    const user = userEvent.setup();
    const { goToList } = renderReport();
    await openDialog(user);
    await user.click(screen.getByRole("radio", { name: "Wrong salary" }));
    await user.click(screen.getByRole("button", { name: "Send report" }));
    expect((await screen.findByRole("status")).textContent).toMatch(/^You reported this job on /);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "Report this job" })).toHaveProperty("disabled", true);
    expect(goToList).not.toHaveBeenCalled();
  });

  it("shows the reported state, with the date and a disabled button, when the job was already reported", () => {
    renderReport(vi.fn(), "2026-12-04T09:30:00Z");
    expect(screen.getByRole("status").textContent).toBe("You reported this job on Dec 4, 2026.");
    expect(screen.getByRole("button", { name: "Report this job" })).toHaveProperty("disabled", true);
  });

  it("lands in the reported state, not a raw error, when the server says it was already reported (409)", async () => {
    const user = userEvent.setup();
    renderReport();
    await openDialog(user);
    await user.click(screen.getByRole("radio", { name: "Wrong salary" }));
    setMockRouteFailure("POST /v1/jobs/{id}/reports", { status: 409, code: "already_reported" });
    await user.click(screen.getByRole("button", { name: "Send report" }));
    expect((await screen.findByRole("status")).textContent).toBe("You already reported this job.");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: "Report this job" })).toHaveProperty("disabled", true);
  });

  it("refuses a second report of the same job in the mock, like the API", async () => {
    const user = userEvent.setup();
    renderReport();
    await openDialog(user);
    await user.click(screen.getByRole("radio", { name: "Wrong salary" }));
    await user.click(screen.getByRole("button", { name: "Send report" }));
    await screen.findByRole("status");
    expect(() => handleCreateReport(JOB_ID, { problem: "role" })).toThrow(/already reported/i);
  });

  it("shows the error and keeps the dialog open on 429, 409 and 404", async () => {
    const user = userEvent.setup();
    renderReport();
    await openDialog(user);
    await user.click(screen.getByRole("radio", { name: "Wrong salary" }));
    const cases = [
      [429, "rate_limited", "You've sent the most reports allowed for today. Try again tomorrow."],
      [409, "profile_required", "Save your profile first, then you can report jobs."],
      [404, "not_found", "This job is no longer available."],
    ] as const;
    for (const [status, code, message] of cases) {
      setMockRouteFailure("POST /v1/jobs/{id}/reports", { status, code });
      await user.click(screen.getByRole("button", { name: "Send report" }));
      expect((await screen.findByRole("alert")).textContent).toBe(message);
      expect(screen.getByRole("dialog")).toBeTruthy();
    }
    expect(filed()).toBeUndefined();
  });

  it("closes on Cancel, on the close button and on Escape, and hands focus back to the button", async () => {
    const user = userEvent.setup();
    renderReport();
    const trigger = screen.getByRole("button", { name: "Report this job" });
    for (const close of [
      () => user.click(screen.getByRole("button", { name: "Cancel" })),
      () => user.click(screen.getByRole("button", { name: "Close" })),
      () => user.keyboard("{Escape}"),
    ]) {
      await openDialog(user);
      await close();
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(document.activeElement).toBe(trigger);
    }
    expect(filed()).toBeUndefined();
  });

  it("starts empty each time it opens", async () => {
    const user = userEvent.setup();
    renderReport();
    await openDialog(user);
    await user.click(screen.getByRole("radio", { name: "Duplicate" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await openDialog(user);
    expect(screen.getByRole("radio", { name: "Duplicate" })).toHaveProperty("checked", false);
    expect(screen.getByRole("button", { name: "Send report" })).toHaveProperty("disabled", true);
  });
});
