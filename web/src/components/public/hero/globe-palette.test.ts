import { describe, expect, it, vi } from "vitest";

import { readGlobePalette } from "./globe-palette";

describe("readGlobePalette", () => {
  it("takes the land from --color-globe-land (Main.dc.html's _globePal.land), not from --color-muted", () => {
    document.documentElement.classList.add("light"); // isDark() then never asks matchMedia, which jsdom lacks
    const asked: string[] = [];
    const spy = vi.spyOn(window, "getComputedStyle").mockReturnValue({
      getPropertyValue: (name: string) => {
        asked.push(name);
        return "";
      },
    } as unknown as CSSStyleDeclaration);
    readGlobePalette(document.body);
    spy.mockRestore();
    document.documentElement.classList.remove("light");
    expect(asked).toContain("--color-globe-land");
    expect(asked).not.toContain("--color-muted");
  });
});
