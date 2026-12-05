import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { darkColors, lightColors } from "@/styles/colors.generated";

import { DialogCloseButton, DialogContent, DialogRoot, DialogTitle } from "./dialog";
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuRoot, DropdownMenuTrigger } from "./dropdown-menu";
import { Field } from "./field";
import { Input } from "./input";
import { Select } from "./select";
import { Switch } from "./switch";
import { SwitchRow } from "./switch-row";
import { TabsList, TabsRoot, TabsTrigger } from "./tabs";
import { TagInput } from "./tag-input";
import { Textarea } from "./textarea";

// Accessibility of the primitives (full rigour, WCAG 2.2 AA): the focus ring and the state colours must keep their
// contrast in both themes, read from the real colour tokens and the real class names. A change to a class or a
// token that breaks contrast fails here.

type Palette = Record<string, string>;
const THEMES: [string, Palette][] = [
  ["light", lightColors],
  ["dark", darkColors],
];

function luminance(hex: string): number {
  const channels = [1, 3, 5].map((i) => {
    const c = Number.parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * (channels[0] ?? 0) + 0.7152 * (channels[1] ?? 0) + 0.0722 * (channels[2] ?? 0);
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return ((hi ?? 0) + 0.05) / ((lo ?? 0) + 0.05);
}

function token(palette: Palette, name: string): string {
  const value = Object.entries(palette).find(([key]) => key === `color-${name}`)?.[1];
  if (value === undefined) {
    throw new Error(`unknown colour token ${name}`);
  }
  return value;
}

/** The colour token a class list draws its focus ring with, e.g. `focus-visible:outline-accent-text`. */
function focusRingToken(className: string): string {
  const match = /(?:focus-visible|has-\[input:focus-visible\]):outline-(?!\d|offset|none)([a-z-]+)/.exec(className);
  if (!match?.[1]) {
    throw new Error(`no focus ring colour in: ${className}`);
  }
  return match[1];
}

const GROUNDS = ["surface", "bg", "panel"];

describe("colour contrast of the tokens the primitives use", () => {
  it.each(THEMES)("%s: body and muted text stay AA (4.5:1) on every ground", (_name, palette) => {
    for (const ground of [...GROUNDS, "chip"]) {
      expect(contrast(token(palette, "text"), token(palette, ground))).toBeGreaterThanOrEqual(4.5);
      expect(contrast(token(palette, "muted"), token(palette, ground))).toBeGreaterThanOrEqual(4.5);
    }
  });

  it.each(THEMES)("%s: error text (danger) is AA on surface", (_name, palette) => {
    expect(contrast(token(palette, "danger"), token(palette, "surface"))).toBeGreaterThanOrEqual(4.5);
  });

  it.each(THEMES)("%s: the primary action text is AA on accent, and the on switch has its 3:1", (_name, palette) => {
    expect(contrast(token(palette, "on-accent"), token(palette, "accent"))).toBeGreaterThanOrEqual(4.5);
    expect(contrast(token(palette, "accent"), token(palette, "surface"))).toBeGreaterThanOrEqual(3);
  });

  it.each(THEMES)("%s: the off switch (border and thumb in muted) has 3:1 on surface", (_name, palette) => {
    expect(contrast(token(palette, "muted"), token(palette, "surface"))).toBeGreaterThanOrEqual(3);
  });

  it.each(THEMES)("%s: the active pill (bg text on text fill) is AA", (_name, palette) => {
    expect(contrast(token(palette, "bg"), token(palette, "text"))).toBeGreaterThanOrEqual(4.5);
  });
});

function Samples(): React.ReactElement {
  return (
    <div>
      <Field label="Name">
        <Input />
      </Field>
      <Field label="Notes">
        <Textarea />
      </Field>
      <Field label="Country">
        <Select>
          <option>Chile</option>
        </Select>
      </Field>
      <Switch aria-label="Digest" />
      <TabsRoot defaultValue="a">
        <TabsList aria-label="Views">
          <TabsTrigger value="a">A</TabsTrigger>
        </TabsList>
      </TabsRoot>
      <TagInput
        label="Titles"
        value={["Go"]}
        onChange={() => undefined}
        removeLabel={(v) => `Remove ${v}`}
        duplicateMessage={(v) => v}
        capMessage={() => ""}
        lengthMessage={() => ""}
      />
    </div>
  );
}

describe("focus rings", () => {
  it("every interactive primitive draws a visible focus ring that keeps 3:1 against its ground in both themes", () => {
    render(<Samples />);
    const rings = [
      screen.getByRole("textbox", { name: "Name" }),
      screen.getByRole("textbox", { name: "Notes" }),
      screen.getByRole("combobox", { name: "Country" }),
      screen.getByRole("switch", { name: "Digest" }),
      screen.getByRole("tab", { name: "A" }),
      screen.getByRole("button", { name: "Remove Go" }),
      // The tag input's ring is drawn on its box, around the inner input.
      screen.getByRole("textbox", { name: "Titles" }).parentElement,
    ];
    for (const el of rings) {
      const ring = focusRingToken(el?.className ?? "");
      for (const [, palette] of THEMES) {
        for (const ground of GROUNDS) {
          expect(contrast(token(palette, ring), token(palette, ground))).toBeGreaterThanOrEqual(3);
        }
      }
    }
  });

  it("the dialog close button keeps a focus ring and a 44 px size", () => {
    render(
      <DialogRoot open>
        <DialogContent>
          <DialogTitle>T</DialogTitle>
          <DialogCloseButton label="Close" />
        </DialogContent>
      </DialogRoot>,
    );
    const close = screen.getByRole("button", { name: "Close" });
    expect(close.className).toContain("size-11");
    const ring = focusRingToken(close.className);
    for (const [, palette] of THEMES) {
      for (const ground of GROUNDS) {
        expect(contrast(token(palette, ring), token(palette, ground))).toBeGreaterThanOrEqual(3);
      }
    }
  });

  it("the menu item keeps a focus ring too", () => {
    render(
      <DropdownMenuRoot open>
        <DropdownMenuTrigger>Menu</DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuItem>Item</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenuRoot>,
    );
    const ring = focusRingToken(screen.getByRole("menuitem", { name: "Item" }).className);
    for (const [, palette] of THEMES) {
      expect(contrast(token(palette, ring), token(palette, "surface"))).toBeGreaterThanOrEqual(3);
    }
  });
});

describe("aria states", () => {
  it("a switch exposes aria-checked and its row is one labelled control", () => {
    render(<SwitchRow label="Daily digest" description="At most one a day" defaultChecked />);
    const sw = screen.getByRole("switch", { name: "Daily digest" });
    expect(sw.getAttribute("aria-checked")).toBe("true");
    expect(sw.getAttribute("aria-describedby")).toBeTruthy();
  });

  it("an invalid field is announced: aria-invalid on the control, role alert on the message", () => {
    render(
      <Field label="Name" error="Required">
        <Input />
      </Field>,
    );
    expect(screen.getByRole("textbox", { name: "Name" }).getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByRole("alert").textContent).toContain("Required");
  });

  it("the active tab is aria-selected and the others are not", () => {
    render(
      <TabsRoot defaultValue="a">
        <TabsList aria-label="Views" variant="segmented">
          <TabsTrigger value="a">A</TabsTrigger>
          <TabsTrigger value="b">B</TabsTrigger>
        </TabsList>
      </TabsRoot>,
    );
    expect(screen.getByRole("tab", { name: "A" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByRole("tab", { name: "B" }).getAttribute("aria-selected")).toBe("false");
  });
});

describe("touch targets", () => {
  it("buttons built from the primitives are at least 44 px high, or grow their hit area to 44 px", () => {
    render(<Samples />);
    const sw = screen.getByRole("switch", { name: "Digest" });
    expect(sw.className).toContain("after:-inset-y-[11px]"); // 22 px drawn + 2 x 11 = 44
    const remove = screen.getByRole("button", { name: "Remove Go" });
    expect(remove.className).toContain("size-11"); // drawn 22 in the pill, built 44 (negative margin)
    expect(screen.getByRole("textbox", { name: "Titles" }).className).toContain("min-h-11");
    expect(screen.getByRole("tab", { name: "A" }).className).toContain("min-h-11");
    expect(screen.getByRole("combobox", { name: "Country" }).className).toContain("h-11");
    expect(screen.getByRole("textbox", { name: "Name" }).className).toContain("min-h-[46px]");
  });
});
