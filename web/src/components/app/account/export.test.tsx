process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { clearMockRouteFailure, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";

import { ExportMyData } from "./export";

function renderExport() {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <ExportMyData locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  clearMockRouteFailure("GET /v1/me/export");
});

describe("ExportMyData (T095)", () => {
  it("downloads a file without ever rendering the export's contents, and disables the button while in flight", async () => {
    const user = userEvent.setup();
    const createObjectURL = vi.fn<(blob: Blob) => string>(() => "blob:mock-url");
    const revokeObjectURL = vi.fn();
    vi.stubGlobal("URL", { ...URL, createObjectURL, revokeObjectURL });
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);

    renderExport();
    const button = screen.getByRole("button", { name: /download/i });
    await user.click(button);

    await waitFor(() => {
      expect(clickSpy).toHaveBeenCalled();
    });

    expect(createObjectURL).toHaveBeenCalledTimes(1);
    const call = createObjectURL.mock.calls.at(0);
    expect(call?.[0]).toBeInstanceOf(Blob);
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:mock-url");

    // The exported fields (e.g. "profile", "exported_at") never reach the
    // DOM — this component only ever hands the response to a download,
    // never to `JSON.parse`/render (data-model.md "Export"; T095's own
    // validation checklist: "The website does not parse or display the
    // contents.").
    expect(screen.queryByText(/exported_at/i)).toBeNull();
    expect(document.body.textContent).not.toContain("profile.v1");

    clickSpy.mockRestore();
  });

  it("shows a loading state while in flight: the button is aria-disabled (it keeps focus) and a second click is ignored", async () => {
    const user = userEvent.setup();
    setMockLatencyMs(300);
    vi.stubGlobal("URL", { ...URL, createObjectURL: vi.fn(() => "blob:mock"), revokeObjectURL: vi.fn() });
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);

    renderExport();
    const button = screen.getByRole("button", { name: /download/i });
    expect(button.getAttribute("aria-disabled")).toBeNull();
    await user.click(button);

    expect(button.getAttribute("aria-disabled")).toBe("true");
    // Never `disabled`: a disabled button drops keyboard focus.
    expect((button as HTMLButtonElement).disabled).toBe(false);
    expect(document.activeElement).toBe(button);
    expect(screen.getAllByText(/preparing your download/i).length).toBeGreaterThan(0);
    await user.click(button);

    await waitFor(() => {
      expect(button.getAttribute("aria-disabled")).toBeNull();
    });
    expect(clickSpy).toHaveBeenCalledTimes(1);
    clickSpy.mockRestore();
  });

  it("shows an explicit, recoverable error on failure — nothing was lost", async () => {
    const user = userEvent.setup();
    setMockRouteFailure("GET /v1/me/export", { status: 503, code: "paused", message: "Paused." });

    renderExport();
    await user.click(screen.getByRole("button", { name: /download/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeTruthy();
    });
    expect(screen.getByText(/download failed/i)).toBeTruthy();
  });
});
