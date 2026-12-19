process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { AdminCompanies } from "./admin-companies";

const ADD = "/v1/admin/companies";
const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;

/** Opens the page and the Add dialog. */
async function openDialog() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminCompanies locale="en" />
    </QueryClientProvider>,
  );
  const user = userEvent.setup();
  const trigger = await screen.findByRole("button", { name: "+ Add company" });
  await screen.findByRole("table", { name: "Companies" });
  await user.click(trigger);
  const dialog = await screen.findByRole("dialog", { name: "Add a company" });
  return { user, trigger, dialog };
}

function postCalls(request: { mock: { calls: unknown[][] } }): unknown[][] {
  return request.mock.calls.filter(([path, method]) => path === ADD && method === "post");
}

function refuse(failure: ApiError) {
  return vi.spyOn(apiClient, "request").mockImplementation((path: string, method: string, ...rest: unknown[]) => {
    if (path === ADD && method === "post") return Promise.reject(failure);
    return real(path, method, ...rest);
  });
}

beforeEach(() => {
  vi.restoreAllMocks();
  window.sessionStorage.clear();
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

describe("Add company dialog", () => {
  it("opens on Company name with labelled fields, and offers only Greenhouse, Lever, Ashby and Gem", async () => {
    const { dialog } = await openDialog();
    const name = within(dialog).getByLabelText(/Company name/);
    expect(document.activeElement).toBe(name);
    const ats = within(dialog).getByLabelText(/^ATS/);
    expect(
      within(ats)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Greenhouse", "Lever", "Ashby", "Gem"]);
    expect(within(dialog).getByText(/Teamtailor and Workday companies are added in the data repo/)).toBeTruthy();
    const board = within(dialog).getByLabelText(/Board id/);
    expect(board.getAttribute("autocomplete")).toBe("off");
    expect(board.getAttribute("inputmode")).toBe("text");
    expect(board.getAttribute("pattern")).toBe("^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$");
  });

  it("checks the fields before sending: names what is wrong under each, sends nothing, focuses the first", async () => {
    const request = vi.spyOn(apiClient, "request");
    const { user, dialog } = await openDialog();
    await user.click(within(dialog).getByRole("button", { name: "Add company" }));
    const name = within(dialog).getByLabelText(/Company name/);
    expect(within(dialog).getByText("Enter the company's name.")).toBeTruthy();
    expect(within(dialog).getByText("This is not a valid board id for this ATS.")).toBeTruthy();
    expect(name.getAttribute("aria-invalid")).toBe("true");
    expect(name.getAttribute("aria-describedby")).toContain("add-name-error");
    expect(document.activeElement).toBe(name);
    expect(postCalls(request)).toHaveLength(0);
  });

  it("uses the ATS's own board-id rule: a dot is fine for Lever and not for Gem", async () => {
    const { user, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText(/Company name/), "Dotted");
    await user.type(within(dialog).getByLabelText(/Board id/), "a.b");
    await user.selectOptions(within(dialog).getByLabelText(/^ATS/), "gem");
    await user.click(within(dialog).getByRole("button", { name: "Add company" }));
    expect(within(dialog).getByText("This is not a valid board id for this ATS.")).toBeTruthy();
    await user.selectOptions(within(dialog).getByLabelText(/^ATS/), "lever");
    await user.click(within(dialog).getByRole("button", { name: "Add company" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  it("a valid company is sent trimmed, closes the dialog, lands in the list as pending and focus returns to the button", async () => {
    const request = vi.spyOn(apiClient, "request");
    const { user, trigger, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText(/Company name/), "  Soylent  ");
    await user.selectOptions(within(dialog).getByLabelText(/^ATS/), "lever");
    await user.type(within(dialog).getByLabelText(/Board id/), "soylent");
    await user.click(within(dialog).getByRole("button", { name: "Add company" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(postCalls(request)[0]?.[2]).toEqual({ body: { name: "Soylent", source: "lever", board: "soylent" } });
    expect(document.activeElement).toBe(trigger);
    const row = (await screen.findAllByRole("row")).find((r) => r.textContent.startsWith("Soylent"));
    expect(row?.textContent).toContain("Not in the data repo yet");
  });

  it("a 409 exists is shown under Board id and the dialog stays open", async () => {
    const { user, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText(/Company name/), "Acme again");
    await user.type(within(dialog).getByLabelText(/Board id/), "acme-labs");
    await user.click(within(dialog).getByRole("button", { name: "Add company" }));
    const message = await within(dialog).findByText("This company is already in the list.");
    expect(
      within(dialog)
        .getByLabelText(/Board id/)
        .getAttribute("aria-describedby"),
    ).toContain(message.id);
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("a 400 invalid from the server is shown under the fields it names", async () => {
    refuse(
      new ApiError(400, "invalid", "x", { error: { code: "invalid", message: "x", fields: ["/board", "/name"] } }),
    );
    const { user, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText(/Company name/), "Fine name");
    await user.type(within(dialog).getByLabelText(/Board id/), "fine-id");
    await user.click(within(dialog).getByRole("button", { name: "Add company" }));
    expect(await within(dialog).findByText("This is not a valid board id for this ATS.")).toBeTruthy();
    expect(within(dialog).getByText("Use 200 characters or fewer.")).toBeTruthy();
  });

  it.each([
    [
      "a 422 host_site",
      new ApiError(422, "host_site", "x", { error: { code: "host_site" } }),
      "This ATS can only be added in the data repo.",
    ],
    [
      "a 503 while paused",
      new ApiError(503, "unavailable", "x"),
      "The change could not be made. Try again in a few minutes.",
    ],
  ] as const)("%s is an error line of the dialog, which stays open", async (_name, failure, message) => {
    refuse(failure);
    const { user, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText(/Company name/), "Fine name");
    await user.type(within(dialog).getByLabelText(/Board id/), "fine-id");
    await user.click(within(dialog).getByRole("button", { name: "Add company" }));
    expect((await within(dialog).findByRole("alert")).textContent).toBe(message);
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("Escape and Cancel close it, send nothing and give focus back to + Add company; it opens empty again", async () => {
    const request = vi.spyOn(apiClient, "request");
    const { user, trigger, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText(/Company name/), "Half done");
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(trigger);
    await user.click(trigger);
    const again = await screen.findByRole("dialog");
    expect(within(again).getByLabelText<HTMLInputElement>(/Company name/).value).toBe("");
    await user.click(within(again).getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(trigger);
    expect(postCalls(request)).toHaveLength(0);
  });

  it("keeps Tab inside the dialog", async () => {
    const { user, dialog } = await openDialog();
    for (let i = 0; i < 8; i++) {
      await user.tab();
      expect(dialog.contains(document.activeElement)).toBe(true);
    }
  });
});
