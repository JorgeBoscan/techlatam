import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { messages } from "@/i18n/dictionaries";
import { SUPPORTED_LOCALES } from "@/i18n/locales";

import { scanTextForJobContent } from "../../../../scripts/check-no-job-text";
import { HeroStage } from "./hero-stage";

// F19 / C-004: the hero is a public page. Whatever scene is showing, it names no
// real job or company and links to no job. Every title is plainly an example.

beforeEach(() => {
  vi.stubGlobal(
    "matchMedia",
    vi.fn(() => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() })),
  );
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function everyScene(locale: (typeof SUPPORTED_LOCALES)[number]): string[] {
  const copy = messages(locale, "hero");
  const { container } = render(<HeroStage copy={copy} />);
  const html: string[] = [];
  for (let n = 1; n <= 5; n++) {
    const label = Object.values(copy.scenes).at(n - 1)?.label ?? "";
    fireEvent.click(screen.getByRole("button", { name: (name) => name.startsWith(`${label} — `) }));
    html.push(container.innerHTML);
  }
  return html;
}

/** Every string under a `meta` or `rest` key, with its dotted path. */
function companySlots(node: unknown, path = ""): { path: string; text: string }[] {
  if (typeof node === "string") {
    return /\.(meta|rest)$/.test(path) ? [{ path, text: node }] : [];
  }
  if (typeof node !== "object" || node === null) {
    return [];
  }
  return Object.entries(node).flatMap(([key, value]) => companySlots(value, path === "" ? key : `${path}.${key}`));
}

describe.each(SUPPORTED_LOCALES)("hero content (%s)", (locale) => {
  it("no scene has job-shaped text, a job link or a link at all", () => {
    for (const html of everyScene(locale)) {
      expect(scanTextForJobContent(html, "hero")).toEqual([]);
      expect(html).not.toMatch(/<a[\s>]/);
      expect(html).not.toMatch(/href=/);
    }
  });

  it("every job title on the stage is marked as an example and every company is a lettered placeholder", () => {
    const hero = messages(locale, "hero");
    const titles = [
      hero.filter.backend.title,
      hero.filter.staff.title,
      hero.filter.data.title,
      hero.rank.backend.title,
      hero.rank.lead.title,
      hero.ask.backend.title,
      hero.ask.lead.title,
    ];
    const marker =
      new Map([
        ["en", "(example)"],
        ["es", "(ejemplo)"],
        ["pt", "(exemplo)"],
      ]).get(locale) ?? "";
    for (const title of titles) {
      expect(title).toContain(marker);
    }
    // Every company-bearing slot is found by walking the whole dictionary (`meta` is "Company X · ...",
    // `rest` is ", Company X · ..."), so a new slot cannot be added without being checked.
    const slots = companySlots(hero);
    expect(slots.map((slot) => slot.path).sort((a, b) => a.localeCompare(b))).toEqual([
      "ask.backend.rest",
      "ask.lead.rest",
      "filter.backend.meta",
      "filter.data.meta",
      "filter.staff.meta",
      "rank.backend.meta",
      "rank.lead.meta",
    ]);
    for (const { path, text } of slots) {
      expect(text, path).toMatch(
        path.endsWith(".rest") ? /^, (Company|Empresa) [A-D] · / : /^(Company|Empresa) [A-D] · /,
      );
    }
  });
});

describe("the job-text scan sees what the hero must not contain", () => {
  it("flags the design's original sample title, so the check above can fail", () => {
    expect(scanTextForJobContent("<strong>Senior Backend Engineer</strong>", "x")).not.toEqual([]);
    expect(scanTextForJobContent('<a href="https://boards.example.org/jobs/123">', "x")).not.toEqual([]);
  });
});
