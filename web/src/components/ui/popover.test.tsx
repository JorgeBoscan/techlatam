import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { PopoverContent, PopoverRoot, PopoverTrigger } from "./popover";

function ExamplePopover(): React.ReactElement {
  return (
    <PopoverRoot>
      <PopoverTrigger>Filters</PopoverTrigger>
      <PopoverContent>
        <button type="button">Apply</button>
      </PopoverContent>
    </PopoverRoot>
  );
}

// Staying on screen near a viewport edge is Radix's collision detection
// (`collisionPadding` wired into `PopoverContent`); jsdom has no layout, so
// that behaviour cannot be asserted here — it belongs to WP02's Playwright
// helper (see tag-input.test.tsx for the same boundary note).
describe("Popover", () => {
  it("opens by keyboard and closes on Escape, restoring focus to the trigger", async () => {
    const user = userEvent.setup();
    render(<ExamplePopover />);

    const trigger = screen.getByRole("button", { name: "Filters" });
    trigger.focus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("button", { name: "Apply" })).not.toBeNull();

    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: "Apply" })).toBeNull();
    });
    expect(document.activeElement).toBe(trigger);
  });
});
