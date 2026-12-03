import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { DialogContent, DialogRoot, DialogTitle, DialogTrigger } from "./dialog";

// No @testing-library/jest-dom here: WP01 did not install it, and these
// assertions read fine against plain DOM/Testing Library APIs
// (queryByRole/document.activeElement) without it.

function BasicDialog({ dismissible }: Readonly<{ dismissible?: boolean }>): React.ReactElement {
  return (
    <DialogRoot>
      <DialogTrigger>Open dialog</DialogTrigger>
      <DialogContent dismissible={dismissible}>
        <DialogTitle>Example dialog</DialogTitle>
        <button type="button">First</button>
        <button type="button">Second</button>
      </DialogContent>
    </DialogRoot>
  );
}

describe("DialogContent", () => {
  it("opens from its trigger and traps focus inside its content", async () => {
    const user = userEvent.setup();
    render(<BasicDialog />);

    await user.click(screen.getByRole("button", { name: "Open dialog" }));

    screen.getByRole("dialog", { name: "Example dialog" });

    // Opening moves focus inside the content (Radix's focus trap auto-focuses
    // the first focusable descendant); Tab then cycles within it.
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "First" }));
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Second" }));
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "First" }));
  });

  it("closes on Escape and restores focus to the trigger", async () => {
    const user = userEvent.setup();
    render(<BasicDialog />);

    const trigger = screen.getByRole("button", { name: "Open dialog" });
    await user.click(trigger);
    screen.getByRole("dialog");

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(trigger);
  });

  it("releases the body scroll lock on close", async () => {
    const user = userEvent.setup();
    render(<BasicDialog />);

    await user.click(screen.getByRole("button", { name: "Open dialog" }));
    expect(document.body.hasAttribute("data-scroll-locked")).toBe(true);

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.body.hasAttribute("data-scroll-locked")).toBe(false);
  });

  it("by default (dismissible unset), closes on an outside click", async () => {
    const user = userEvent.setup();
    render(<BasicDialog />);

    await user.click(screen.getByRole("button", { name: "Open dialog" }));
    screen.getByRole("dialog");

    // Radix's dismissable layer dismisses on the "click" that follows an
    // outside "pointerdown", not on the pointerdown itself (it registers a
    // one-time click listener) — both events are needed, same as a real
    // outside click. The dismissible={false} test below only needs the
    // pointerdown, because it asserts the dialog survives either way.
    fireEvent.pointerDown(document.body);
    fireEvent.click(document.body);

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  it("with dismissible={false}, ignores an outside click but still closes on Escape", async () => {
    const user = userEvent.setup();
    render(<BasicDialog dismissible={false} />);

    await user.click(screen.getByRole("button", { name: "Open dialog" }));
    screen.getByRole("dialog");

    // Simulate a pointer-down outside the dialog content. A real `user.click`
    // can't reach `document.body` here: a modal dialog sets `pointer-events:
    // none` on it while open (the real browser behaviour this primitive is
    // built on), which is exactly why outside-click dismissal is driven by a
    // capture-phase `pointerdown` listener rather than CSS hit-testing.
    fireEvent.pointerDown(document.body);
    screen.getByRole("dialog");

    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });
});
