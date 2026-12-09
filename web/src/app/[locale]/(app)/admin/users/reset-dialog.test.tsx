import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { ResetDialog } from "./reset-dialog";

const EMAIL = "Ana.Sample@example.test";

function setup(over: { pending?: boolean; error?: string } = {}) {
  const onSubmit = vi.fn();
  const onOpenChange = vi.fn();
  render(
    <ResetDialog
      locale="en"
      open
      email={EMAIL}
      pending={over.pending ?? false}
      error={over.error}
      onSubmit={onSubmit}
      onOpenChange={onOpenChange}
      returnTo={() => null}
    />,
  );
  const input = screen.getByLabelText("Type the email to confirm");
  const reset = screen.getByRole("button", { name: "Reset" });
  return { onSubmit, onOpenChange, input, reset, user: userEvent.setup() };
}

describe("ResetDialog", () => {
  it("names the account and lists what is deleted and what is kept", () => {
    setup();
    expect(screen.getByRole("dialog", { name: `Reset ${EMAIL}?` })).toBeTruthy();
    expect(screen.getByText("Deleted")).toBeTruthy();
    expect(screen.getByText(/tracked jobs and statuses/)).toBeTruthy();
    expect(screen.getByText("Kept")).toBeTruthy();
    expect(screen.getByText(/The account and sign-in, role and status/)).toBeTruthy();
  });

  it("opens with focus in the email field and Reset disabled", () => {
    const { input, reset } = setup();
    expect(document.activeElement).toBe(input);
    expect((reset as HTMLButtonElement).disabled).toBe(true);
  });

  it.each([
    ["a partial email", "Ana.Sample"],
    ["a case-changed email", "ana.sample@example.test"],
    ["the email with a trailing space", `${EMAIL} `],
  ])("keeps Reset disabled for %s and sends nothing", async (_name, typed) => {
    const { input, reset, user, onSubmit } = setup();
    await user.type(input, typed);
    expect((reset as HTMLButtonElement).disabled).toBe(true);
    await user.type(input, "{Enter}");
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("enables Reset on the exact email, and Enter or a click sends the request", async () => {
    const { input, reset, user, onSubmit } = setup();
    await user.type(input, EMAIL);
    expect((reset as HTMLButtonElement).disabled).toBe(false);
    await user.type(input, "{Enter}");
    expect(onSubmit).toHaveBeenCalledTimes(1);
    await user.click(reset);
    expect(onSubmit).toHaveBeenCalledTimes(2);
  });

  it("closes on Cancel and on Escape without a request", async () => {
    const { user, onSubmit, onOpenChange } = setup();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    await user.keyboard("{Escape}");
    expect(onOpenChange).toHaveBeenCalledTimes(2);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("is busy while the request is in flight and ignores a second submit", async () => {
    const { input, reset, user, onSubmit } = setup({ pending: true });
    await user.type(input, EMAIL);
    expect(reset.getAttribute("aria-busy")).toBe("true");
    await user.click(reset);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("shows the error inside the dialog", () => {
    setup({ error: "That didn't work." });
    expect(screen.getByRole("alert").textContent).toBe("That didn't work.");
  });
});
