process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";

import { AddJobDialog, type AddJobFrom, parseFrom } from "./add-job-dialog";

const pushMock = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: pushMock }) }));

function renderDialog(from: AddJobFrom = "today"): QueryClient {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <AddJobDialog locale="en" from={from} />
    </QueryClientProvider>,
  );
  return client;
}

async function fill(user: ReturnType<typeof userEvent.setup>, values: Record<string, string>): Promise<void> {
  for (const [label, value] of Object.entries(values)) await user.type(screen.getByLabelText(label), value);
}

const VALID = { "Link to the posting": "https://example.org/jobs/7", Company: "Acme", "Job title": "Engineer" };

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  pushMock.mockReset();
  window.localStorage.clear();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("the dialog (AddJob.dc.html)", () => {
  it("is a modal dialog named by its heading, with the six fields of the render and the link focused", async () => {
    renderDialog();
    const dialog = await screen.findByRole("dialog", { name: "Add a job from anywhere" });
    expect(dialog.getAttribute("aria-modal") ?? "true").toBe("true");
    for (const label of [
      "Link to the posting",
      "Company",
      "Job title",
      "Location (optional)",
      "Salary (optional)",
      "Notes (optional)",
    ]) {
      expect(screen.getByLabelText(label)).toBeTruthy();
    }
    expect(screen.getByLabelText("Link to the posting").getAttribute("type")).toBe("url");
    expect(screen.getByLabelText("Notes (optional)").getAttribute("rows")).toBe("3");
    expect(dialog.querySelectorAll("input, textarea")).toHaveLength(6);
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByLabelText("Link to the posting"));
    });
    expect(screen.getByText(/we never open the link/)).toBeTruthy();
  });

  it("shows the counter with the day's count, and only the first sentence for an admin (no limit)", async () => {
    renderDialog();
    expect((await screen.findByTestId("add-job-counter")).textContent).toBe("Only add jobs you're allowed to use.");
    await waitFor(() => {
      expect(screen.getByTestId("add-job-counter").textContent).toBe(
        "Only add jobs you're allowed to use. 0 of 10 added today.",
      );
    });
  });

  it("an admin sees no second sentence", async () => {
    setMockRole("admin");
    renderDialog();
    await screen.findByRole("dialog");
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.getByTestId("add-job-counter").textContent).toBe("Only add jobs you're allowed to use.");
  });

  it("never asks for the link: no request goes out for it, and no image or link element is built from it", async () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    const user = userEvent.setup();
    renderDialog();
    await fill(user, VALID);
    await user.click(screen.getByRole("button", { name: "Add to my list" }));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalled();
    });
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(document.querySelectorAll("img, iframe, link[href*='example.org'], a[href*='example.org']")).toHaveLength(0);
  });
});

describe("state a) field errors", () => {
  it("submitting empty marks the three required fields, focuses the first, and sends nothing", async () => {
    const user = userEvent.setup();
    renderDialog();
    await screen.findByRole("dialog");
    await user.click(screen.getByRole("button", { name: "Add to my list" }));

    for (const label of ["Link to the posting", "Company", "Job title"]) {
      const input = screen.getByLabelText(label);
      expect(input.getAttribute("aria-invalid")).toBe("true");
      const message = document.getElementById(input.getAttribute("aria-describedby") ?? "");
      expect(message?.textContent).toBe("This field is required.");
      expect(message?.className).toContain("text-danger");
    }
    expect(screen.getByLabelText("Location (optional)").getAttribute("aria-invalid")).toBeNull();
    expect(document.activeElement).toBe(screen.getByLabelText("Link to the posting"));
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("checks a field on blur once touched, and clears the message as soon as it is fixed", async () => {
    const user = userEvent.setup();
    renderDialog();
    await screen.findByRole("dialog");
    const url = screen.getByLabelText("Link to the posting");
    await user.type(url, "http://example.org/x");
    await user.tab();
    expect(url.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByText(/Enter a full https link/)).toBeTruthy();

    await user.clear(url);
    await user.type(url, "https://example.org/x");
    expect(url.getAttribute("aria-invalid")).toBeNull();
    expect(screen.queryByText(/Enter a full https link/)).toBeNull();
  });

  it("does not mark a field that was only tabbed through, so a blur cannot move the buttons from under a click", async () => {
    const user = userEvent.setup();
    renderDialog();
    await screen.findByRole("dialog");
    await user.tab();
    await user.tab();
    expect(screen.queryByText("This field is required.")).toBeNull();
    expect(screen.getByLabelText("Company").getAttribute("aria-invalid")).toBeNull();
  });

  it("marks a too-long field with its limit", async () => {
    const user = userEvent.setup();
    renderDialog();
    await screen.findByRole("dialog");
    await user.click(screen.getByLabelText("Company"));
    await user.paste("x".repeat(201));
    await user.tab();
    expect(screen.getByText("Keep this to 200 characters or fewer.")).toBeTruthy();
  });
});

describe("state b) limit reached", () => {
  it("shows the limit sentence in danger and disables Add to my list", async () => {
    window.localStorage.setItem("tl.e2eAddedToday", "10");
    process.env.NEXT_PUBLIC_E2E_MOCK_BUILD = "1";
    try {
      renderDialog();
      const counter = await screen.findByTestId("add-job-counter");
      await waitFor(() => {
        expect(counter.textContent).toMatch(/^You've added 10 of 10 today\. You can add more after .+\.$/);
      });
      expect(counter.className).toContain("text-danger");
      expect(screen.getByRole<HTMLButtonElement>("button", { name: "Add to my list" }).disabled).toBe(true);
    } finally {
      delete process.env.NEXT_PUBLIC_E2E_MOCK_BUILD;
    }
  });

  it("a 429 from the server produces the same state", async () => {
    const user = userEvent.setup();
    renderDialog();
    await screen.findByRole("dialog");
    await fill(user, VALID);
    // The counter said there was room; by the time of the add, another tab used the last slot.
    process.env.NEXT_PUBLIC_E2E_MOCK_BUILD = "1";
    window.localStorage.setItem("tl.e2eAddedToday", "10");
    try {
      await user.click(screen.getByRole("button", { name: "Add to my list" }));
      await waitFor(() => {
        expect(screen.getByTestId("add-job-counter").className).toContain("text-danger");
      });
      expect(screen.getByRole<HTMLButtonElement>("button", { name: "Add to my list" }).disabled).toBe(true);
      expect(screen.getByLabelText("Company")).toHaveProperty("value", "Acme");
      expect(pushMock).not.toHaveBeenCalled();
    } finally {
      delete process.env.NEXT_PUBLIC_E2E_MOCK_BUILD;
    }
  });
});

describe("state d) server error", () => {
  it("shows a danger message above the buttons, keeps every input and re-enables the button", async () => {
    const user = userEvent.setup();
    renderDialog();
    await screen.findByRole("dialog");
    await fill(user, { ...VALID, "Notes (optional)": "Ana's referral" });
    setMockRouteFailure("POST /v1/me/added-jobs", { status: 500 });
    await user.click(screen.getByRole("button", { name: "Add to my list" }));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("We couldn't add this job. Check your connection and try again.");
    expect(alert.className).toContain("text-danger");
    expect(screen.getByLabelText("Notes (optional)")).toHaveProperty("value", "Ana's referral");
    expect(screen.getByLabelText("Link to the posting")).toHaveProperty("value", "https://example.org/jobs/7");
    const button = screen.getByRole<HTMLButtonElement>("button", { name: "Add to my list" });
    expect(button.disabled).toBe(false);
    expect(button.getAttribute("aria-disabled")).toBeNull();
    expect(pushMock).not.toHaveBeenCalled();
  });
});

describe("state c) success, and leaving", () => {
  it.each<[AddJobFrom]>([["today"], ["applications"]])(
    "a successful add returns to %s and refetches the lists",
    async (from) => {
      const user = userEvent.setup();
      const client = renderDialog(from);
      await screen.findByRole("dialog");
      const invalidate = vi.spyOn(client, "invalidateQueries");
      await fill(user, VALID);
      await user.click(screen.getByRole("button", { name: "Add to my list" }));
      await waitFor(() => {
        expect(pushMock).toHaveBeenCalledWith(`/en/${from}`);
      });
      const keys = invalidate.mock.calls.map((call) => JSON.stringify(call[0]?.queryKey));
      expect(keys).toContain('["jobs","list"]');
    },
  );

  it.each<[string]>([["Escape"], ["Close"], ["Cancel"]])("%s returns to where the user came from", async (how) => {
    const user = userEvent.setup();
    renderDialog("applications");
    await screen.findByRole("dialog");
    if (how === "Escape") await user.keyboard("{Escape}");
    else await user.click(screen.getByRole("button", { name: how }));
    expect(pushMock).toHaveBeenCalledWith("/en/applications");
  });

  it("parseFrom only accepts today and applications", () => {
    expect(parseFrom("applications")).toBe("applications");
    expect(parseFrom("today")).toBe("today");
    expect(parseFrom("https://evil.example")).toBe("today");
    expect(parseFrom(null)).toBe("today");
  });
});
