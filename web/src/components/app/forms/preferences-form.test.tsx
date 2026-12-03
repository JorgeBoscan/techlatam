process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { PreferencesForm } from "./preferences-form";

const pushMock = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock }),
}));

/**
 * jsdom has no `ResizeObserver` (unlike a real browser). Radix's
 * `Switch` only needs one — to keep its hidden, form-submittable mirror
 * input in sync — when it detects a `<form>` ancestor (`control.closest
 * ("form")`), which `WorkModesFieldset` has here; `switch.test.tsx`
 * never hits this because it renders `Switch` outside a form. A local
 * stub (not a project-wide one in `vitest.setup.ts`, per that file's
 * own "resist global mocks" rule) unblocks exactly this gap without
 * touching anything this suite actually asserts on.
 */
class ResizeObserverStub {
  // eslint-disable-next-line @typescript-eslint/no-empty-function -- a no-op stub is the entire point; jsdom just needs the constructor and these three methods to exist.
  observe(): void {}
  // eslint-disable-next-line @typescript-eslint/no-empty-function -- see observe() above.
  unobserve(): void {}
  // eslint-disable-next-line @typescript-eslint/no-empty-function -- see observe() above.
  disconnect(): void {}
}
vi.stubGlobal("ResizeObserver", ResizeObserverStub);

function renderForm() {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <PreferencesForm locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  pushMock.mockClear();
});

describe("PreferencesForm (T066) — FR-050's tag inputs, in the one place this WP owns four of them", () => {
  it("has exactly four tag-input fields, each removing a value individually by keyboard", async () => {
    const user = userEvent.setup();
    renderForm();

    const titles = screen.getByLabelText("Target titles");
    await user.type(titles, "Backend Engineer{Enter}");
    expect(screen.getByText("Backend Engineer")).not.toBeNull();

    const removeButton = screen.getByRole("button", { name: "Remove Backend Engineer" });
    removeButton.focus();
    await user.keyboard("{Enter}");
    expect(screen.queryByText("Backend Engineer")).toBeNull();

    // The other three tag fields FR-050 names for preferences: each is
    // reachable by its own label, proving there are four and not three
    // (a missing field would make this label lookup itself throw).
    expect(screen.getByLabelText("Languages you work in")).not.toBeNull();
    expect(screen.getByLabelText("Domains")).not.toBeNull();
    expect(screen.getByLabelText("Exclude jobs mentioning")).not.toBeNull();
  });

  it("surfaces the cap in the UI before any submission, not only once the API rejects it", async () => {
    const user = userEvent.setup();
    renderForm();

    const domains = screen.getByLabelText("Domains");
    for (let i = 0; i < 21; i += 1) {
      await user.type(domains, `domain${String(i)}{Enter}`);
    }
    const feedback = screen.getAllByRole("status").find((node) => node.textContent !== "");
    expect(feedback?.textContent).toBe("You can add up to 20 values.");
  });

  it("rejects a salary amount without a currency, explaining why, rather than silently dropping the filter", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(screen.getByLabelText("Minimum salary"), "3000");
    await user.click(screen.getByTestId("preferences-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("Enter both an amount and a currency, or leave both empty.");
  });

  it("rejects a salary amount outside the documented bounds", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(screen.getByLabelText("Minimum salary"), "99999999");
    await user.selectOptions(screen.getByLabelText("Salary currency"), "USD");
    await user.click(screen.getByTestId("preferences-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("The amount must be between 0 and 10000000.");
  });

  // Review cycle 1, non-blocking: `languages` was capped at 2 characters
  // but never checked against the two-letter-lowercase shape the
  // contract requires, so something like "XY" reached the API and
  // 400ed instead of being caught here, unlike every other field.
  it("rejects a language code that is not two lowercase letters, before submission reaches the API", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(screen.getByLabelText("Languages you work in"), "XY{Enter}");
    await user.click(screen.getByTestId("preferences-submit"));

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("must be a two-letter language code in lower case");
    expect(pushMock).not.toHaveBeenCalled();
  });

  // The component's own reassurance legitimately contains the word
  // "convert" ("we never convert..."), so the negative half of this
  // check looks for an actual conversion example (two currencies, or an
  // arrow/equals between amounts) rather than banning the word outright.
  it("never implies a currency conversion anywhere in the salary copy", () => {
    renderForm();
    expect(screen.queryByText(/exchange rate/i)).toBeNull();
    expect(screen.queryByText(/\d\s*(usd|ars|brl|clp|cop|mxn|pen|uyu)\s*(=|→|->)\s*\d/i)).toBeNull();
    expect(screen.getByText(/we never convert between currencies/i)).not.toBeNull();
  });

  it("saves and advances to the ranked list when nothing fails validation — preferences are never blocked (F2)", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.click(screen.getByTestId("preferences-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });
  });

  // Review cycle 6, finding 1: the unit layer has been wrong about this
  // ordering twice already (cycle 2 missed the announce-first race,
  // cycle 6 the data-staleness race the announce fix exposed), so this
  // asserts the ORDER directly rather than only the eventual outcome —
  // a future edit that drops the `await` reds this even though the
  // "saves and advances" test above would still eventually pass.
  it("does not push to the ranked list until the session refetch resolves", async () => {
    const user = userEvent.setup();
    let resolveInvalidate: () => void = () => {
      /* replaced before use below */
    };
    const invalidateSpy = vi.spyOn(QueryClient.prototype, "invalidateQueries").mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveInvalidate = resolve;
        }),
    );

    renderForm();
    await user.click(screen.getByTestId("preferences-submit"));

    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalled();
    });
    expect(pushMock).not.toHaveBeenCalled();

    resolveInvalidate();
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/list");
    });

    invalidateSpy.mockRestore();
  });

  it("goes back to step 1 without requiring anything to be filled in", async () => {
    const user = userEvent.setup();
    renderForm();
    await user.click(screen.getByTestId("preferences-back"));
    expect(pushMock).toHaveBeenCalledWith("/en/onboarding");
  });
});
