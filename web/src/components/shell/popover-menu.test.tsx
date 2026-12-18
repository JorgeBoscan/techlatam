import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { PopoverMenu } from "./popover-menu";

function renderMenu(): void {
  render(
    <>
      <PopoverMenu
        role="menu"
        triggerLabel="Account menu"
        panelLabel="Account"
        triggerClassName="trigger"
        panelClassName="panel"
        triggerContent="JB"
      >
        {(close) => (
          <>
            <button type="button" role="menuitem">
              First
            </button>
            <button type="button" role="menuitem" onClick={close}>
              Second
            </button>
            <button type="button" role="menuitem">
              Third
            </button>
          </>
        )}
      </PopoverMenu>
      <button type="button">elsewhere</button>
    </>,
  );
}

describe("PopoverMenu", () => {
  it("the button announces the popup and its state", async () => {
    const user = userEvent.setup();
    renderMenu();
    const trigger = screen.getByRole("button", { name: "Account menu" });
    expect(trigger.getAttribute("aria-haspopup")).toBe("menu");
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    await user.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByRole("menu", { name: "Account" })).toBeDefined();
  });

  it("ArrowDown on the closed button opens it and focuses the first row", async () => {
    const user = userEvent.setup();
    renderMenu();
    screen.getByRole("button", { name: "Account menu" }).focus();
    await user.keyboard("{ArrowDown}");
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "First" }));
  });

  it("arrows wrap, Home and End jump", async () => {
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByRole("button", { name: "Account menu" }));
    await user.keyboard("{ArrowUp}");
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "Third" }));
    await user.keyboard("{ArrowDown}");
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "First" }));
    await user.keyboard("{End}");
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "Third" }));
    await user.keyboard("{Home}");
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "First" }));
  });

  it("Escape closes it and returns focus to the button", async () => {
    const user = userEvent.setup();
    renderMenu();
    const trigger = screen.getByRole("button", { name: "Account menu" });
    await user.click(trigger);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it("Tab leaves and closes it; a click elsewhere closes it", async () => {
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByRole("button", { name: "Account menu" }));
    await user.tab();
    expect(screen.queryByRole("menu")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Account menu" }));
    await user.click(screen.getByRole("button", { name: "elsewhere" }));
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("a row that calls close() closes it and returns focus to the button", async () => {
    const user = userEvent.setup();
    renderMenu();
    const trigger = screen.getByRole("button", { name: "Account menu" });
    await user.click(trigger);
    await user.click(screen.getByRole("menuitem", { name: "Second" }));
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it("clicking the button again closes it", async () => {
    const user = userEvent.setup();
    renderMenu();
    const trigger = screen.getByRole("button", { name: "Account menu" });
    await user.click(trigger);
    await user.click(trigger);
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("without a triggerLabel the button has no aria-label and is named by its content", () => {
    render(
      <PopoverMenu
        role="menu"
        panelLabel="Account"
        triggerClassName="trigger"
        panelClassName="panel"
        triggerContent="Named by content"
      >
        {() => null}
      </PopoverMenu>,
    );
    const trigger = screen.getByRole("button", { name: "Named by content" });
    expect(trigger.hasAttribute("aria-label")).toBe(false);
  });
});
