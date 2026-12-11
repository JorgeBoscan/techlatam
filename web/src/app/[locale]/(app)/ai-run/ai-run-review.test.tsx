process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { type MockReviewScenario, setMockReviewState } from "@/lib/api-mock/reviews";

import { ReviewCard } from "./ai-run-review";

const ID = "00000000-0000-4000-8000-0000000000a1";

type Request = (path: string, method: string, init?: { body?: unknown }) => Promise<unknown>;

let calls: { path: string; method: string; body: unknown }[];
let real: Request;

function renderCard(scenario: MockReviewScenario) {
  setMockReviewState(scenario);
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ReviewCard locale="en" rankingId={ID} />
    </QueryClientProvider>,
  );
}

const card = () => screen.queryByTestId("ai-run-review");
const reviewCalls = () => calls.filter((c) => c.path.includes("/review"));

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("user");
  calls = [];
  real = apiClient.request.bind(apiClient) as unknown as Request;
  vi.spyOn(apiClient, "request").mockImplementation((path: string, method: string, init?: { body?: unknown }) => {
    calls.push({ path, method, body: init?.body });
    return real(path, method, init);
  });
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ReviewCard, offer (AIRun.dc.html:50-55)", () => {
  it("shows the title, Not now, five 1-to-5 star radios, the comment box, Send review and the privacy note", async () => {
    renderCard("offer");
    expect(await screen.findByRole("heading", { name: "How is techlatam working for you?" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Not now" })).toBeTruthy();

    const group = screen.getByRole("radiogroup", { name: "Your rating" });
    const radios = screen.getAllByRole("radio");
    expect(radios).toHaveLength(5);
    expect(group.contains(radios[0] ?? null)).toBe(true);
    expect(screen.getByLabelText("1 star")).toBeTruthy();
    for (const n of [2, 3, 4, 5]) expect(screen.getByLabelText(`${String(n)} stars`)).toBeTruthy();

    const box = screen.getByLabelText("Comment (optional, up to 500 characters)");
    expect(box.tagName).toBe("TEXTAREA");
    expect(box.getAttribute("rows")).toBe("3");
    expect(screen.getByRole("button", { name: "Send review" })).toBeTruthy();
    expect(screen.getByText("Only the techlatam team sees reviews. You can change yours this month.")).toBeTruthy();
  });

  it("will not send without a star, and says so", async () => {
    const user = userEvent.setup();
    renderCard("offer");
    await user.click(await screen.findByRole("button", { name: "Send review" }));
    expect(screen.getByRole("alert").textContent).toBe("Choose a rating from 1 to 5 stars.");
    expect(reviewCalls().filter((c) => c.method === "put")).toHaveLength(0);
  });

  it("sends the stars and the trimmed comment, then shows the card as sent and editable", async () => {
    const user = userEvent.setup();
    renderCard("offer");
    await user.click(await screen.findByLabelText("4 stars"));
    await user.type(screen.getByLabelText(/^Comment/), "  Useful  ");
    await user.click(screen.getByRole("button", { name: "Send review" }));

    await screen.findByRole("button", { name: "Update review" });
    expect(reviewCalls().find((c) => c.method === "put")?.body).toEqual({ stars: 4, comment: "Useful" });
    expect(screen.getByText("Sent. You can change it this month.")).toBeTruthy();
    expect(screen.getByLabelText<HTMLInputElement>("4 stars").checked).toBe(true);
    expect(screen.queryByRole("button", { name: "Not now" })).toBeNull();
  });

  it("leaves the comment out when it is blank", async () => {
    const user = userEvent.setup();
    renderCard("offer");
    await user.click(await screen.findByLabelText("1 star"));
    await user.type(screen.getByLabelText(/^Comment/), "   ");
    await user.click(screen.getByRole("button", { name: "Send review" }));
    await screen.findByRole("button", { name: "Update review" });
    expect(reviewCalls().find((c) => c.method === "put")?.body).toEqual({ stars: 1 });
  });

  it("counts characters only from 450", async () => {
    const user = userEvent.setup();
    renderCard("offer");
    const box = await screen.findByLabelText(/^Comment/);
    await user.click(box);
    await user.paste("a".repeat(449));
    expect(screen.queryByText(/\/ 500/)).toBeNull();
    await user.paste("b");
    expect(screen.getByText("450 / 500")).toBeTruthy();
    await user.paste("c".repeat(100));
    expect(screen.getByText("500 / 500")).toBeTruthy();
    expect((box as HTMLTextAreaElement).value).toHaveLength(500);
  });

  it("Not now hides the card and tells the server, once", async () => {
    const user = userEvent.setup();
    renderCard("offer");
    await user.click(await screen.findByRole("button", { name: "Not now" }));
    await waitFor(() => {
      expect(card()).toBeNull();
    });
    expect(reviewCalls().filter((c) => c.method === "post")).toHaveLength(1);
  });

  it("answers a network failure with an inline error, keeps what was typed and never opens a dialog", async () => {
    const user = userEvent.setup();
    renderCard("offer");
    await user.click(await screen.findByLabelText("5 stars"));
    await user.type(screen.getByLabelText(/^Comment/), "keep me");
    vi.spyOn(apiClient, "request").mockRejectedValue(new Error("offline"));
    await user.click(screen.getByRole("button", { name: "Send review" }));

    expect((await screen.findByRole("alert")).textContent).toBe("We couldn't save your review. Try again.");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByLabelText<HTMLTextAreaElement>(/^Comment/).value).toBe("keep me");
    expect(screen.getByRole("button", { name: "Send review" })).toBeTruthy();
  });
});

describe("ReviewCard, the states with no render (maintainer-approved 2026-12-10)", () => {
  it("sent: the same card with the values filled in, the note and an Update review button", async () => {
    renderCard("sent");
    expect(await screen.findByRole("button", { name: "Update review" })).toBeTruthy();
    expect(screen.getByLabelText<HTMLInputElement>("4 stars").checked).toBe(true);
    expect(screen.getByLabelText<HTMLTextAreaElement>(/^Comment/).value).toContain("Useful.");
    expect(screen.getByText("Sent. You can change it this month.")).toBeTruthy();
  });

  it("locked: the values read-only, the chosen star still marked, the locked note, no button", async () => {
    const user = userEvent.setup();
    renderCard("locked");
    await screen.findByTestId("ai-run-review");
    expect(screen.queryByRole("button")).toBeNull();
    // Not `disabled`: a disabled radio is drawn in the browser's dimmed style, which hides which star was chosen. The group is
    // read-only instead, the chosen radio keeps the accent fill, and a click changes nothing.
    expect(screen.getByRole("radiogroup", { name: "Your rating" }).getAttribute("aria-readonly")).toBe("true");
    for (const radio of screen.getAllByRole("radio")) expect((radio as HTMLInputElement).disabled).toBe(false);
    expect(screen.getByLabelText<HTMLInputElement>("4 stars").checked).toBe(true);
    await user.click(screen.getByLabelText("2 stars"));
    expect(screen.getByLabelText<HTMLInputElement>("4 stars").checked).toBe(true);
    expect(screen.getByLabelText<HTMLInputElement>("2 stars").checked).toBe(false);
    expect(screen.getByLabelText<HTMLTextAreaElement>(/^Comment/).readOnly).toBe(true);
    expect(screen.getByText(/Your review is locked/)).toBeTruthy();
  });
});

describe("ReviewCard, where it does not show", () => {
  it.each<MockReviewScenario>(["dismissed", "none"])("shows nothing for %s", async (scenario) => {
    renderCard(scenario);
    await waitFor(() => {
      expect(reviewCalls().length).toBeGreaterThan(0);
    });
    expect(card()).toBeNull();
  });

  it("shows nothing and asks nothing for an admin", async () => {
    setMockRole("admin");
    renderCard("offer");
    await waitFor(() => {
      expect(calls.some((c) => c.path === "/v1/me")).toBe(true);
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(card()).toBeNull();
    expect(reviewCalls()).toHaveLength(0);
  });

  it("shows nothing when the request fails, and never blocks", async () => {
    vi.spyOn(apiClient, "request").mockImplementation((path: string) =>
      path === "/v1/me" ? real(path, "get") : Promise.reject(new Error("offline")),
    );
    renderCard("offer");
    await new Promise((resolve) => setTimeout(resolve, 30));
    expect(card()).toBeNull();
  });
});
