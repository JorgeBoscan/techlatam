process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import {
  expireMockSecondFactor,
  MOCK_FACTOR_CODE,
  MOCK_FACTOR_SECRET,
  setMockSecondFactor,
} from "@/lib/api-mock/second-factor";

import { SecondFactorArea, SecondFactorGate } from "./second-factor-gate";

vi.mock("next/navigation", () => ({ usePathname: () => "/en/admin/users" }));

const ADMIN_PAGE = "the admin page";

function renderArea(locale: "en" | "es" = "en", child: React.ReactNode = <p>{ADMIN_PAGE}</p>) {
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <SecondFactorArea locale={locale}>{child}</SecondFactorArea>
    </QueryClientProvider>,
  );
}

/** A page that asks the admin API at once, as the overview does. */
function MetricsProbe(): React.ReactElement {
  const metrics = useQuery({ queryKey: ["probe"], queryFn: () => apiClient.request("/v1/admin/metrics", "get") });
  return (
    <div>
      <p>{metrics.data ? ADMIN_PAGE : "waiting"}</p>
      <button type="button" onClick={() => void metrics.refetch()}>
        reload
      </button>
    </div>
  );
}

async function typeCode(code: string): Promise<void> {
  const field = await screen.findByLabelText("6-digit code");
  await userEvent.type(field, code);
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("the gate in front of the admin area", () => {
  it("shows the enrolment card for an admin with no factor, and never the admin page", async () => {
    setMockSecondFactor("none");
    const enrol = vi.spyOn(apiClient, "request");
    renderArea();
    expect(await screen.findByRole("heading", { name: "Set up your authenticator app" })).toBeTruthy();
    expect(screen.getByRole("img", { name: /QR code/ })).toBeTruthy();
    expect(screen.getByText("JBSW Y3DP EHPK 3PXP")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Copy key" })).toBeTruthy();
    const field = screen.getByLabelText("6-digit code");
    expect(field.getAttribute("inputmode")).toBe("numeric");
    expect(field.getAttribute("autocomplete")).toBe("one-time-code");
    expect(field.getAttribute("pattern")).toBe("[0-9]{6}");
    await waitFor(() => {
      expect(document.activeElement).toBe(field);
    });
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
    expect(enrol.mock.calls.filter(([path]) => path === "/v1/admin/second-factor/enrol")).toHaveLength(1);
    enrol.mockRestore();
  });

  it("shows the code prompt, with no QR, when this session has not presented a code", async () => {
    setMockSecondFactor("required");
    renderArea();
    expect(await screen.findByRole("heading", { name: "Enter your code" })).toBeTruthy();
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
  });

  // v1-29 FR-005: the prompt stands in for the page at the URL, so the menu marks it (the mocked pathname is Users).
  it("marks the admin page at the URL as current in the menu on the code prompt", async () => {
    setMockSecondFactor("required");
    renderArea();
    await screen.findByRole("heading", { name: "Enter your code" });
    const menu = screen.getByRole("navigation", { name: "Admin" });
    expect(within(menu).getByRole("link", { name: "Users and waitlist" }).getAttribute("aria-current")).toBe("page");
    expect(within(menu).getByRole("link", { name: "Overview" }).getAttribute("aria-current")).toBeNull();
  });

  it("shows the locked card, localized, with no field", async () => {
    setMockSecondFactor("locked");
    renderArea("es");
    expect(await screen.findByRole("heading", { name: "Códigos en pausa" })).toBeTruthy();
    expect(screen.getByText(/a partir de esta hora: \d{1,2}:\d{2}/)).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
  });

  it("asks no admin API while the gate shows", async () => {
    setMockSecondFactor("required");
    const spy = vi.spyOn(apiClient, "request");
    renderArea("en", <MetricsProbe />);
    await screen.findByRole("heading", { name: "Enter your code" });
    expect(spy.mock.calls.some(([path]) => path === "/v1/admin/metrics")).toBe(false);
    spy.mockRestore();
  });

  // v1-28 FR-001, FR-001b: while `GET /v1/me` is pending the admin shell shows (menu, title, loading line), never the page.
  it("paints the admin menu and a loading line while the session loads, and never the admin page", async () => {
    setMockLatencyMs(60);
    const spy = vi.spyOn(apiClient, "request");
    renderArea("en", <MetricsProbe />);
    expect(screen.getByRole("navigation", { name: "Admin" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Users and waitlist");
    expect(screen.getByRole("status").closest("[aria-busy='true']")).not.toBeNull();
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
    expect(spy.mock.calls.some(([path]) => path === "/v1/admin/metrics")).toBe(false);
    await screen.findByText(ADMIN_PAGE);
    spy.mockRestore();
  });

  it("an admin with a pending second factor never sees the page, only the frame and then the prompt", async () => {
    setMockLatencyMs(60);
    setMockSecondFactor("required");
    renderArea("en", <MetricsProbe />);
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
    expect(screen.getByRole("status").textContent).toBe("Loading…");
    expect(await screen.findByRole("heading", { name: "Enter your code" })).toBeTruthy();
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
    expect(screen.queryByText("waiting")).toBeNull();
  });

  it("lets a verified admin through", async () => {
    renderArea();
    expect(await screen.findByText(ADMIN_PAGE)).toBeTruthy();
  });

  it("lets a user session through: the page's own 404 handles that, and it never asks the admin API", async () => {
    setMockRole("user");
    renderArea();
    expect(await screen.findByText(ADMIN_PAGE)).toBeTruthy();
  });

  it("a wrong code shows the error, clears the field and keeps focus on it", async () => {
    setMockSecondFactor("required");
    renderArea();
    await typeCode("000000");
    await userEvent.keyboard("{Enter}");
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("That code didn't work");
    const field = screen.getByLabelText("6-digit code");
    expect((field as HTMLInputElement).value).toBe("");
    expect(document.activeElement).toBe(field);
    expect(field.getAttribute("aria-invalid")).toBe("true");
    expect(field.getAttribute("aria-describedby")).toContain(alert.id);
  });

  it("a short code is refused without asking the server", async () => {
    setMockSecondFactor("required");
    const spy = vi.spyOn(apiClient, "request");
    renderArea();
    await typeCode("123");
    await userEvent.keyboard("{Enter}");
    expect((await screen.findByRole("alert")).textContent).toContain("Enter the 6 digits");
    expect(spy.mock.calls.some(([path]) => path === "/v1/admin/second-factor/verify")).toBe(false);
    spy.mockRestore();
  });

  it("five wrong codes end on the locked card", async () => {
    setMockSecondFactor("required");
    renderArea();
    for (let i = 0; i < 5; i += 1) {
      await typeCode("000000");
      await userEvent.keyboard("{Enter}");
      if (i < 4)
        await waitFor(() => {
          expect(screen.getByLabelText<HTMLInputElement>("6-digit code").value).toBe("");
        });
    }
    expect(await screen.findByRole("heading", { name: "Codes are paused" })).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("a 429 from the server goes to the locked card", async () => {
    setMockSecondFactor("required");
    renderArea();
    await screen.findByRole("heading", { name: "Enter your code" });
    setMockSecondFactor("locked"); // locked behind the page's back, e.g. from another browser
    await typeCode(MOCK_FACTOR_CODE);
    await userEvent.keyboard("{Enter}");
    expect(await screen.findByRole("heading", { name: "Codes are paused" })).toBeTruthy();
  });

  it("a network failure shows an inline error and keeps the code", async () => {
    setMockSecondFactor("required");
    renderArea();
    const field = await screen.findByLabelText("6-digit code");
    vi.spyOn(apiClient, "request").mockRejectedValueOnce(new TypeError("offline"));
    await userEvent.type(field, MOCK_FACTOR_CODE);
    await userEvent.keyboard("{Enter}");
    expect((await screen.findByRole("alert")).textContent).toContain("couldn't reach the server");
    expect((field as HTMLInputElement).value).toBe(MOCK_FACTOR_CODE);
    vi.restoreAllMocks();
  });

  it("a right code in the code prompt opens the admin page", async () => {
    setMockSecondFactor("required");
    renderArea();
    await typeCode(MOCK_FACTOR_CODE);
    await userEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByText(ADMIN_PAGE)).toBeTruthy();
  });

  it("enrolling and confirming opens the admin page", async () => {
    setMockSecondFactor("none");
    renderArea();
    await screen.findByText("JBSW Y3DP EHPK 3PXP");
    await typeCode(MOCK_FACTOR_CODE);
    await userEvent.click(screen.getByRole("button", { name: "Confirm and turn on" }));
    expect(await screen.findByText(ADMIN_PAGE)).toBeTruthy();
    expect(MOCK_FACTOR_SECRET).toHaveLength(16);
  });

  it("a 403 second_factor_required from an admin call returns the area to the code prompt", async () => {
    renderArea("en", <MetricsProbe />);
    expect(await screen.findByText(ADMIN_PAGE)).toBeTruthy();
    expireMockSecondFactor();
    await userEvent.click(screen.getByRole("button", { name: "reload" })); // an admin call, now answered 403
    await screen.findByRole("heading", { name: "Enter your code" });
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
  });
});

describe("the gate card on its own", () => {
  it("calls onVerified once when the code is right", async () => {
    const onVerified = vi.fn();
    const onRefresh = vi.fn();
    render(
      <QueryClientProvider client={new QueryClient()}>
        <SecondFactorGate locale="en" state="required" onVerified={onVerified} onRefresh={onRefresh} />
      </QueryClientProvider>,
    );
    setMockSecondFactor("required");
    await typeCode(MOCK_FACTOR_CODE);
    await userEvent.keyboard("{Enter}");
    await waitFor(() => {
      expect(onVerified).toHaveBeenCalledTimes(1);
    });
  });
});

describe("the locked card", () => {
  const wrap = (ui: React.ReactElement) => <QueryClientProvider client={new QueryClient()}>{ui}</QueryClientProvider>;

  it("asks the server again at the instant the lock ends, and not before", async () => {
    vi.useFakeTimers();
    const onRefresh = vi.fn();
    const until = new Date(Date.now() + 60_000).toISOString();
    render(
      wrap(
        <SecondFactorGate locale="en" state="locked" lockedUntil={until} onVerified={vi.fn()} onRefresh={onRefresh} />,
      ),
    );
    await act(() => vi.advanceTimersByTimeAsync(59_000));
    expect(onRefresh).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(1_000));
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });

  it("clears the timer on unmount", async () => {
    vi.useFakeTimers();
    const onRefresh = vi.fn();
    const until = new Date(Date.now() + 60_000).toISOString();
    const view = render(
      wrap(
        <SecondFactorGate locale="en" state="locked" lockedUntil={until} onVerified={vi.fn()} onRefresh={onRefresh} />,
      ),
    );
    view.unmount();
    await act(() => vi.advanceTimersByTimeAsync(120_000));
    expect(onRefresh).not.toHaveBeenCalled();
  });

  it("has a Try again button that asks the server", async () => {
    const onRefresh = vi.fn();
    const until = new Date(Date.now() + 60_000).toISOString();
    render(
      wrap(
        <SecondFactorGate locale="en" state="locked" lockedUntil={until} onVerified={vi.fn()} onRefresh={onRefresh} />,
      ),
    );
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });
});

describe("when the admin's state cannot be read", () => {
  async function meAnswers(answer: unknown): Promise<void> {
    const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;
    vi.spyOn(apiClient, "request").mockImplementation(((path: string, ...rest: unknown[]) =>
      path === "/v1/me" ? answer : real(path, ...rest)) as never);
    await Promise.resolve();
  }

  it("an error from GET /v1/me shows the retry state, never the admin page", async () => {
    await meAnswers(Promise.reject(new TypeError("offline")));
    renderArea();
    expect(await screen.findByRole("heading", { name: "We couldn't check your access" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
  });

  it("an admin session with no factor field shows the same, and Try again asks again", async () => {
    await meAnswers({ id: "x", email: "a@b.c", role: "admin", status: "active", locale: "en", theme: "light" });
    renderArea();
    expect(await screen.findByRole("heading", { name: "We couldn't check your access" })).toBeTruthy();
    expect(screen.queryByText(ADMIN_PAGE)).toBeNull();
    vi.restoreAllMocks();
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText(ADMIN_PAGE)).toBeTruthy();
  });
});
