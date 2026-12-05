process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { SUPPORTED_LOCALES } from "@/i18n/locales";
import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock/store";
import { darkColors, lightColors } from "@/styles/colors.generated";

import { ApplicationsHeader } from "./applications-header";
import { ApplicationsToolbar } from "./applications-toolbar";
import { ApplicationMiniCard } from "./board/application-mini-card";
import { ApplicationRow } from "./list/application-row";
import { DEFAULT_APPLICATIONS_STATE } from "./types";

// Full rigour (WCAG 2.2 AA): an accessible name starts with the visible text (label in name, SC 2.5.3), in every
// language, and the text colours the design draws keep their contrast in both themes.

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

const noop = (): void => undefined;

/** The text a user sees on the control; a checkbox shows its wrapping label's text. */
function visibleText(el: Element): string {
  return (el.closest("label") ?? el).textContent.trim();
}

function accessibleName(el: Element): string {
  return el.getAttribute("aria-label") ?? visibleText(el);
}

describe("label in name (SC 2.5.3)", () => {
  it.each(SUPPORTED_LOCALES)("every control's name starts with its visible text (%s)", (locale) => {
    const job = at(jobRecords, 3).job;
    const { container } = render(
      <QueryClientProvider client={new QueryClient()}>
        <ApplicationsHeader locale={locale} view="board" onViewChange={noop} />
        <ApplicationsToolbar
          locale={locale}
          state={DEFAULT_APPLICATIONS_STATE}
          onQueryChange={noop}
          onShowClosedChange={noop}
        />
        <ApplicationMiniCard job={job} status="applied" locale={locale} />
        <ApplicationRow job={job} status="saved" locale={locale} />
      </QueryClientProvider>,
    );
    const controls = [...container.querySelectorAll('button, a, input[type="checkbox"], input[type="text"]')];
    expect(controls.length).toBeGreaterThanOrEqual(6);
    for (const el of controls) {
      const visible = visibleText(el);
      if (visible === "" || (el.tagName === "INPUT" && el.getAttribute("type") === "text")) continue;
      expect(
        accessibleName(el).toLowerCase().startsWith(visible.toLowerCase()),
        `${accessibleName(el)} / ${visible}`,
      ).toBe(true);
    }
  });
});

describe("ARIA references", () => {
  it("the List / Board tabs point at no element that is missing (aria-valid-attr-value)", () => {
    const { container } = render(<ApplicationsHeader locale="en" view="board" onViewChange={noop} />);
    const referencing = [...container.querySelectorAll("[aria-controls]")];
    for (const el of referencing) {
      expect(container.ownerDocument.getElementById(el.getAttribute("aria-controls") ?? "")).not.toBeNull();
    }
  });
});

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

describe("contrast of the text the page draws (SC 1.4.3, 4.5:1)", () => {
  const pairs: [string, string][] = [
    ["muted", "chip"], // the Score and status chips
    ["muted", "panel"], // the column counts
    ["muted", "surface"], // company, meta and the drag tile
    ["muted", "bg"], // the subtitle and the scope note
    ["text", "surface"],
    ["text", "panel"], // the column headings
  ];
  for (const [theme, palette] of [
    ["light", lightColors],
    ["dark", darkColors],
  ] as const) {
    it.each(pairs)(`${theme}: %s on %s`, (fg, bg) => {
      const fgHex = (palette as Record<string, string>)[`color-${fg}`];
      const bgHex = (palette as Record<string, string>)[`color-${bg}`];
      if (!fgHex || !bgHex) throw new Error(`missing token ${fg} or ${bg}`);
      expect(contrast(fgHex, bgHex)).toBeGreaterThanOrEqual(4.5);
    });
  }
});
