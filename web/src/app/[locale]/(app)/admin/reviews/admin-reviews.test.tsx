process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Component, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { MOCK_ADMIN_REVIEWS_KEY } from "@/lib/api-mock/reviews";

import { AdminReviews } from "./admin-reviews";

class Boundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  override state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  override render() {
    return this.state.failed ? <p>not found</p> : this.props.children;
  }
}

function renderPage() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <Boundary>
        <AdminReviews locale="en" />
      </Boundary>
    </QueryClientProvider>,
  );
}

function tile(label: string): HTMLElement {
  const card = screen.getByText(label).closest("[data-tile]");
  if (!(card instanceof HTMLElement)) throw new Error(`no tile for ${label}`);
  return card;
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  window.sessionStorage.clear();
});

afterEach(() => {
  window.sessionStorage.clear();
  vi.restoreAllMocks();
});

describe("AdminReviews (AdminReviews.dc.html)", () => {
  it("shows the heading, the three tiles, the distribution 5 to 1 and the latest comments", async () => {
    renderPage();
    expect(await screen.findByRole("heading", { level: 1, name: "Service reviews" })).toBeTruthy();
    await screen.findByText("Latest comments");

    expect(tile("Average").textContent).toContain("4.2 / 5");
    expect(tile("Average").textContent).toContain("118 reviews");
    expect(tile("This month").textContent).toContain("4.4 / 5");
    expect(tile("This month").textContent).toContain("23 reviews");
    expect(tile("With comments").textContent).toContain("61%");

    const rows = within(screen.getByTestId("reviews-distribution")).getAllByText(/^\d stars?$/);
    expect(rows.map((r) => r.textContent)).toEqual(["5 stars", "4 stars", "3 stars", "2 stars", "1 star"]);
    expect(within(screen.getByTestId("reviews-distribution")).getByText("54")).toBeTruthy();

    const latest = within(screen.getByTestId("reviews-latest"));
    expect(latest.getByText("5 stars · Dec 9, 2026")).toBeTruthy();
    expect(latest.getByText("Found three roles I would not have searched for.")).toBeTruthy();
    expect(latest.getAllByRole("listitem")).toHaveLength(3);
  });

  it("says 1 star, in the singular, for the lowest row (the render's '1 stars' is a typo)", async () => {
    renderPage();
    await screen.findByText("Latest comments");
    expect(screen.queryByText("1 stars")).toBeNull();
    expect(screen.getByText("1 star")).toBeTruthy();
  });

  it("links to itself in the admin menu, after Job reports, as the current page", async () => {
    renderPage();
    const link = await screen.findByRole("link", { name: "Service reviews" });
    expect(link.getAttribute("aria-current")).toBe("page");
    expect(link.getAttribute("href")).toBe("/en/admin/reviews");
    const menu = screen.getByRole("navigation", { name: "Admin" });
    const names = within(menu)
      .getAllByRole("link")
      .map((a) => a.textContent);
    expect(names.indexOf("Service reviews")).toBe(names.indexOf("Job reports") + 1);
  });

  it("shows a comment as text, never as markup", async () => {
    const real = apiClient.request.bind(apiClient) as unknown as (...a: unknown[]) => Promise<unknown>;
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
      path === "/v1/admin/reviews"
        ? Promise.resolve({
            all_time: { average: 5, count: 1 },
            this_month: { average: 5, count: 1 },
            with_comment_pct: 100,
            distribution: { "1": 0, "2": 0, "3": 0, "4": 0, "5": 1 },
            latest: [{ stars: 5, comment: '<img src=x onerror="alert(1)"><b>hi</b>', date: "2026-12-09" }],
          })
        : real(path, ...rest),
    );
    const { container } = renderPage();
    await screen.findByText(/onerror/);
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("b")).toBeNull();
  });

  it("shows zero figures and an empty-list line when there are no reviews", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_REVIEWS_KEY, "empty");
    renderPage();
    await screen.findByText("No reviews yet.");
    expect(tile("Average").textContent).toContain("0.0 / 5");
    expect(tile("Average").textContent).toContain("0 reviews");
    expect(tile("With comments").textContent).toContain("0%");
    expect(screen.queryAllByRole("listitem")).toHaveLength(0);
  });

  it("shows an error with a retry, not a blank page", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_REVIEWS_KEY, "error");
    const user = userEvent.setup();
    renderPage();
    expect((await screen.findByRole("alert")).textContent).toContain("We couldn't load the reviews");
    window.sessionStorage.removeItem(MOCK_ADMIN_REVIEWS_KEY);
    await user.click(screen.getByRole("button", { name: "Try again" }));
    await screen.findByText("Latest comments");
  });

  it("is the not-found page for a user session, and asks for nothing", async () => {
    setMockRole("user");
    const spy = vi.spyOn(apiClient, "request");
    renderPage();
    await screen.findByText("not found");
    expect(spy.mock.calls.some(([path]) => path.includes("/admin/reviews"))).toBe(false);
  });
});
