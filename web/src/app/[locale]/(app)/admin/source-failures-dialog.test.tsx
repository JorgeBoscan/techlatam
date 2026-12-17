process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactElement, useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import type { AdminSourceFailures } from "@/lib/queries/admin";

import { errorLabel, SourceFailuresDialog, useFailuresDialog } from "./source-failures-dialog";

const FAILURES = "/v1/admin/sources/{source}/failures";
const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;
const AT = "2026-12-16T09:30:00Z";

/** The chip: a button that opens the dialog for Get on Board, like the Partial and Failed chips of both views. */
function Harness(): ReactElement {
  const dialog = useFailuresDialog();
  return (
    <>
      <button
        type="button"
        onClick={(event) => {
          dialog.open("getonbrd", event.currentTarget);
        }}
      >
        Failed
      </button>
      <SourceFailuresDialog locale="en" dialog={dialog} />
    </>
  );
}

/** A table row whose chip is a different element after a status change, as a polled list re-renders it. */
function TableHarness({ onReady }: { readonly onReady: (swap: () => void) => void }): ReactElement {
  const dialog = useFailuresDialog();
  const [status, setStatus] = useState("Failed");
  onReady(() => {
    setStatus("Partial");
  });
  return (
    <>
      <table aria-label="Sources">
        <thead>
          <tr>
            <th scope="col">Status</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>
              <button
                key={status}
                type="button"
                onClick={(event) => {
                  dialog.open("getonbrd", event.currentTarget);
                }}
              >
                {status}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
      <SourceFailuresDialog locale="en" dialog={dialog} />
    </>
  );
}

function renderHarness() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <Harness />
    </QueryClientProvider>,
  );
}

function answer(body: AdminSourceFailures | ApiError) {
  return vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) => {
    if (path !== FAILURES) return real(path, ...rest);
    return body instanceof ApiError ? Promise.reject(body) : Promise.resolve(body);
  });
}

function failures(over: Partial<AdminSourceFailures> = {}): AdminSourceFailures {
  return {
    source: "getonbrd",
    run_started_at: AT,
    recorded: true,
    failures: [],
    more: 0,
    not_started: 0,
    unsaved: 0,
    crashed: 0,
    ...over,
  };
}

async function openDialog(): Promise<HTMLElement> {
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Failed" }));
  return screen.findByRole("dialog");
}

/** The item at `i`, failing the test when it is missing (the lint rules allow neither `!` nor a cast). */
function nth<T>(items: readonly T[], i: number): T {
  const item = items.at(i);
  if (item === undefined) throw new Error(`no item at ${String(i)}`);
  return item;
}

beforeEach(() => {
  vi.restoreAllMocks();
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

describe("errorLabel", () => {
  it.each([
    [{ kind: "http_status", status: 401 }, "401 unauthorized"],
    [{ kind: "http_status", status: 403 }, "403 forbidden"],
    [{ kind: "http_status", status: 404 }, "404 not found"],
    [{ kind: "http_status", status: 410 }, "410 gone"],
    [{ kind: "http_status", status: 429 }, "429 too many requests"],
    [{ kind: "http_status", status: 503 }, "503 server error"],
    [{ kind: "http_status", status: 418 }, "HTTP 418"],
    [{ kind: "http_status" }, "HTTP 0"],
    [{ kind: "bot_challenge" }, "blocked by a challenge"],
    [{ kind: "cap" }, "response too large"],
    [{ kind: "timeout" }, "timed out"],
    [{ kind: "bad_shape" }, "unexpected response"],
    [{ kind: "other" }, "other error"],
  ] as const)("%j reads %s", (failure, label) => {
    expect(errorLabel("en", failure as Parameters<typeof errorLabel>[1])).toBe(label);
  });
});

describe("SourceFailuresDialog", () => {
  it("lists each failure with its target, error and time, and the run's start in the subtitle", async () => {
    answer(
      failures({
        failures: [
          { target: "puzzle-consulting-services", kind: "http_status", status: 404, at: AT },
          { target: "acme-slow", kind: "timeout", at: AT },
        ],
      }),
    );
    renderHarness();
    const dialog = await openDialog();
    expect(within(dialog).getByText("Failures in the last run — Get on Board")).toBeTruthy();
    const table = await within(dialog).findByRole("table", { name: "Failures" });
    const rows = within(table).getAllByRole("row");
    expect(rows).toHaveLength(3); // header and two failures
    expect(within(nth(rows, 1)).getByText("puzzle-consulting-services")).toBeTruthy();
    expect(within(nth(rows, 1)).getByText("404 not found")).toBeTruthy();
    expect(within(nth(rows, 2)).getByText("timed out")).toBeTruthy();
    expect(within(dialog).getByText(/Run started/)).toBeTruthy();
    expect(within(dialog).queryByText(/more\./)).toBeNull();
  });

  it("says how many failures were not listed", async () => {
    answer(failures({ failures: [{ target: "a", kind: "cap", at: AT }], more: 10 }));
    renderHarness();
    const dialog = await openDialog();
    expect(await within(dialog).findByText("And 10 more.")).toBeTruthy();
  });

  it("says no details were recorded for a run from before the list existed", async () => {
    answer(failures({ recorded: false }));
    renderHarness();
    const dialog = await openDialog();
    expect(await within(dialog).findByText("No details were recorded for this run.")).toBeTruthy();
    expect(within(dialog).queryByRole("table")).toBeNull();
  });

  it("the lost-work lines use the dialog's muted text, like its other secondary lines (FR-012)", async () => {
    answer(failures({ unsaved: 7 }));
    renderHarness();
    const dialog = await openDialog();
    const list = (await within(dialog).findByText("Jobs that could not be saved: 7")).closest("ul");
    expect(list?.classList.contains("text-muted")).toBe(true);
  });

  it("a Partial run with no failed target names what it lost, never 'no failed board'", async () => {
    answer(failures({ unsaved: 7, not_started: 3, crashed: 2 }));
    renderHarness();
    const dialog = await openDialog();
    expect(await within(dialog).findByText("Jobs that could not be saved: 7")).toBeTruthy();
    expect(within(dialog).getByText("Tasks that never started: 3")).toBeTruthy();
    expect(within(dialog).getByText("Jobs saved with unknown features: 2")).toBeTruthy();
    expect(within(dialog).queryByText("No failed board or company was listed for this run.")).toBeNull();
    expect(within(dialog).queryByRole("table")).toBeNull();
  });

  it("names only the counts that are above zero", async () => {
    answer(failures({ unsaved: 7 }));
    renderHarness();
    const dialog = await openDialog();
    expect(await within(dialog).findByText("Jobs that could not be saved: 7")).toBeTruthy();
    expect(within(dialog).queryByText(/Tasks that never started/)).toBeNull();
    expect(within(dialog).queryByText(/unknown features/)).toBeNull();
  });

  it("keeps the list of failed targets and adds the counts under it", async () => {
    answer(failures({ failures: [{ target: "a", kind: "cap", at: AT }], unsaved: 4 }));
    renderHarness();
    const dialog = await openDialog();
    expect(await within(dialog).findByRole("table", { name: "Failures" })).toBeTruthy();
    expect(within(dialog).getByText("Jobs that could not be saved: 4")).toBeTruthy();
  });

  it("says so when a recorded run listed nobody", async () => {
    answer(failures());
    renderHarness();
    const dialog = await openDialog();
    expect(await within(dialog).findByText("No failed board or company was listed for this run.")).toBeTruthy();
  });

  it("shows a loading line, then an error line when the request fails", async () => {
    answer(new ApiError(500, "internal", "boom"));
    renderHarness();
    const dialog = await openDialog();
    expect((await within(dialog).findByRole("alert")).textContent).toContain("couldn't load the failures");
  });

  it("renders a target as text, never as markup", async () => {
    answer(failures({ failures: [{ target: "<img src=x onerror=alert(1)>", kind: "other", at: AT }] }));
    renderHarness();
    const dialog = await openDialog();
    expect(await within(dialog).findByText("<img src=x onerror=alert(1)>")).toBeTruthy();
    expect(dialog.querySelector("img")).toBeNull();
  });

  it("moves focus into the dialog, closes on Escape and gives focus back to the chip (NFR-003)", async () => {
    answer(failures({ failures: [{ target: "a", kind: "cap", at: AT }] }));
    renderHarness();
    const chip = screen.getByRole("button", { name: "Failed" });
    const dialog = await openDialog();
    expect(dialog.contains(document.activeElement)).toBe(true);
    await userEvent.setup().keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(chip);
  });

  it("closes from the footer button and the header button, and each returns focus to the chip", async () => {
    answer(failures({ recorded: false }));
    renderHarness();
    const chip = screen.getByRole("button", { name: "Failed" });
    for (const which of ["header", "footer"]) {
      const dialog = await openDialog();
      const buttons = within(dialog).getAllByRole("button", { name: "Close" });
      await userEvent.setup().click(nth(buttons, which === "header" ? 0 : buttons.length - 1));
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(document.activeElement).toBe(chip);
    }
  });

  it("when polling replaced the chip while it was open, focus goes to the table, never to body", async () => {
    answer(failures({ recorded: false }));
    let swap: () => void = () => undefined;
    render(
      <QueryClientProvider client={new QueryClient()}>
        <TableHarness
          onReady={(fn) => {
            swap = fn;
          }}
        />
      </QueryClientProvider>,
    );
    const old = screen.getByRole("button", { name: "Failed" });
    const user = userEvent.setup();
    await user.click(old);
    await screen.findByRole("dialog");
    act(() => {
      swap();
    });
    expect(old.isConnected).toBe(false);
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement).toBe(screen.getByRole("table", { name: "Sources" }));
  });

  it("asks nothing while it is closed, and once per opening", async () => {
    const request = answer(failures({ recorded: false }));
    renderHarness();
    expect(request.mock.calls.filter(([path]) => path === FAILURES)).toHaveLength(0);
    await openDialog();
    await screen.findByText("No details were recorded for this run.");
    expect(request.mock.calls.filter(([path]) => path === FAILURES)).toHaveLength(1);
  });
});
