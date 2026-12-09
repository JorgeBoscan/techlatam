import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import {
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "./dialog";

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

  it("covers the sticky app header: the scrim and the panel share its z-50 layer and are portaled after it", async () => {
    const user = userEvent.setup();
    render(<BasicDialog />);

    await user.click(screen.getByRole("button", { name: "Open dialog" }));

    const panel = screen.getByRole("dialog");
    const scrim = panel.previousElementSibling;
    expect(scrim?.className).toContain("bg-(--color-scrim)");
    // The headers (app, minimal, public) are `sticky z-50`; a lower scrim (z-40) left the header uncovered.
    expect(scrim?.className.split(" ")).toContain("z-50");
    expect(panel.className.split(" ")).toContain("z-50");
  });
});

describe("DialogContent look (TokenCreate.dc.html, DiscardDialog.dc.html)", () => {
  function open(maxWidth?: 480 | 520 | 720, className?: string): HTMLElement {
    render(
      <DialogRoot open>
        <DialogContent maxWidth={maxWidth} className={className}>
          <DialogHeader>
            <DialogTitle>Create a token</DialogTitle>
            <DialogCloseButton label="Close" />
          </DialogHeader>
          <DialogDescription>Body</DialogDescription>
          <DialogFooter>
            <button type="button">Cancel</button>
          </DialogFooter>
        </DialogContent>
      </DialogRoot>,
    );
    return screen.getByRole("dialog");
  }

  it("is the full-screen surface on phones and the 18 px panel with a menu shadow from 641 px", () => {
    const { className } = open();
    for (const phone of ["fixed", "inset-0", "h-full", "w-full", "bg-surface", "p-4"]) {
      expect(className.split(" ")).toContain(phone);
    }
    expect(className).not.toMatch(/(^| )(rounded|border|shadow)/); // none of them below 641 px
    for (const desktop of [
      "min-[641px]:rounded-[18px]",
      "min-[641px]:border",
      "min-[641px]:border-border",
      "min-[641px]:shadow-menu",
      "min-[641px]:p-7",
      "min-[641px]:top-[72px]",
    ]) {
      expect(className.split(" ")).toContain(desktop);
    }
  });

  it.each([480, 520, 720] as const)("takes its width from the maxWidth prop (%i)", (width) => {
    expect(open(width).className).toContain(`min-[641px]:max-w-[${String(width)}px]!`);
  });

  it("keeps a caller's width class and adds no `!` override when no maxWidth is passed", () => {
    const { className } = open(undefined, "sm:max-w-2xl");
    expect(className.split(" ")).toContain("sm:max-w-2xl");
    expect(className).not.toMatch(/max-w-\[\d+px\]!/); // the `!` class would override it
  });

  it("falls back to the base width (28 rem) when neither is given", () => {
    expect(open().className.split(" ")).toContain("sm:max-w-md");
  });

  it("gives the title 24 px Space Grotesk 700, the body muted 15 px, and a 44 px close button", () => {
    open();
    expect(screen.getByRole("heading", { name: "Create a token" }).className).toContain("font-display text-2xl");
    expect(screen.getByRole("heading", { name: "Create a token" }).className).toContain("font-bold");
    expect(screen.getByText("Body").className).toContain("text-muted");
    expect(screen.getByText("Body").className).toContain("text-[15px]");
    expect(screen.getByRole("button", { name: "Close" }).className).toContain("size-11");
  });

  it("the close button closes the dialog", async () => {
    const user = userEvent.setup();
    render(
      <DialogRoot defaultOpen>
        <DialogContent>
          <DialogTitle>T</DialogTitle>
          <DialogCloseButton label="Close" />
        </DialogContent>
      </DialogRoot>,
    );
    await user.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });
});
