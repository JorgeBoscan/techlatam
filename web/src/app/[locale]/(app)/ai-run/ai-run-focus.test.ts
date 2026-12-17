import { describe, expect, it, vi } from "vitest";

import { focusClear } from "./ai-run-focus";

describe("focusClear", () => {
  it("scrolls the least it takes (nearest, so a visible answer stays put) and focuses without a second scroll", () => {
    const element = document.createElement("p");
    element.tabIndex = -1;
    document.body.append(element);
    const scrollIntoView = vi.fn();
    element.scrollIntoView = scrollIntoView;
    const focus = vi.spyOn(element, "focus");

    focusClear(element);

    expect(scrollIntoView).toHaveBeenCalledWith({ block: "nearest" });
    expect(focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(document.activeElement).toBe(element);
  });

  it("does nothing for no element", () => {
    expect(() => {
      focusClear(null);
    }).not.toThrow();
  });
});
