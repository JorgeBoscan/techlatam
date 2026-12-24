process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { MOCK_ADMIN_USAGE_KEY } from "@/lib/api-mock/admin-usage";

import { AdminUsage } from "./admin-usage";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  window.sessionStorage.clear();
});
afterEach(() => {
  window.sessionStorage.clear();
  vi.restoreAllMocks();
});

function renderPage() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminUsage locale="en" />
    </QueryClientProvider>,
  );
}

/** Opens the page on the CV statistics tab, the stand-in answering `variant`; waits for the first thing it draws. */
async function openCv(variant?: string, wait: string | RegExp = "Group totals only.") {
  if (variant) window.sessionStorage.setItem(MOCK_ADMIN_USAGE_KEY, variant);
  const user = userEvent.setup();
  renderPage();
  await user.click(await screen.findByRole("tab", { name: "CV statistics" }));
  await screen.findByText(wait);
  return user;
}

const panel = (): HTMLElement => screen.getByRole("tabpanel");
const skillsCard = (): HTMLElement => screen.getByTestId("usage-cv-skills");
const skillNames = (): string[] =>
  within(skillsCard())
    .getAllByRole("rowheader")
    .map((h) => h.textContent);
const rowOf = (name: string): HTMLElement => {
  const row = within(skillsCard()).getByRole("rowheader", { name }).closest("tr");
  if (!row) throw new Error(`no row for ${name}`);
  return row;
};
const sortedHead = (): HTMLElement | undefined =>
  within(skillsCard())
    .getAllByRole("columnheader")
    .find((h) => h.hasAttribute("aria-sort"));

describe("CV statistics, the figures", () => {
  it("draws the header line, the note, the tiles, the funnel, the tailored card, both tables and the footer", async () => {
    await openCv();
    expect(screen.getByRole("tab", { name: "CV statistics" }).getAttribute("id")).toBe("tu-tab-cv");
    expect(panel().getAttribute("aria-labelledby")).toBe("tu-tab-cv");
    expect(
      screen.getByText(
        /^142\s+people have agreed to CV statistics · last update Dec 22 · jobs applied to in the last 7 days$/,
      ),
    ).toBeTruthy();
    const note = screen.getByRole("note");
    expect(note.textContent).toContain("Any group under 20 people shows “fewer than 20”.");
    for (const eyebrow of ["People who agreed", "Jobs applied to", "Interview rate", "Offer rate"]) {
      expect(screen.getAllByText(eyebrow).length).toBeGreaterThan(0);
    }
    expect(screen.getByText("of 1,860 signed-up users")).toBeTruthy();
    expect(screen.getByText("applied → interview")).toBeTruthy();
    const funnel = screen.getByTestId("usage-cv-results");
    expect(within(funnel).getByText("26 % of applied")).toBeTruthy();
    expect(within(funnel).getByText("5 % of applied")).toBeTruthy();
    const tailored = screen.getByTestId("usage-cv-tailored");
    expect(within(tailored).getByRole("rowheader", { name: "Tailored with techlatam" })).toBeTruthy();
    expect(within(tailored).getByRole("rowheader", { name: "Not tailored" })).toBeTruthy();
    const roles = screen.getByTestId("usage-cv-roles");
    expect(
      within(roles)
        .getAllByRole("rowheader")
        .map((h) => h.textContent),
    ).toContain("Engineering · Lead / Staff");
    expect(
      screen.getByText("Groups under 20 people are hidden, so no one can be singled out from their CV."),
    ).toBeTruthy();
  });

  it("shows vs average as the points above or below the overall rate", async () => {
    await openCv();
    expect(within(rowOf("Go")).getByText("▲11 pts")).toBeTruthy();
    expect(within(rowOf("PostgreSQL")).getByText("▼5 pts")).toBeTruthy();
  });

  it("every vs average chip is the row's shown rate minus the Interview rate tile's shown rate, in whole points", async () => {
    await openCv();
    const shownRate = (el: HTMLElement): number =>
      Number(
        Array.from(el.querySelectorAll("td"))
          .map((td) => /^(\d+) %$/.exec(td.textContent)?.[1])
          .find((n) => n !== undefined),
      );
    const overall = Number(/Interview rate(\d+) %/.exec(panel().textContent)?.[1]); // the tile
    const chips = within(skillsCard()).getAllByText(/^[▲▼] ?\d+ pts$|^0 pts$/);
    expect(chips.length).toBeGreaterThan(0);
    for (const chip of chips) {
      const row = chip.closest("tr") as HTMLElement;
      const diff = shownRate(row) - overall;
      const arrow = diff > 0 ? "▲" : "▼";
      const expected = diff === 0 ? "0 pts" : `${arrow}${String(Math.abs(diff))} pts`;
      expect(chip.textContent, row.textContent).toBe(expected);
    }
  });

  it("keeps the range when it switches to the tab, and asks for it", async () => {
    const request = vi.spyOn(apiClient, "request");
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: "30 days" }));
    await user.click(await screen.findByRole("tab", { name: "CV statistics" }));
    await screen.findByText(/jobs applied to in the last 30 days/);
    expect(screen.getByRole("button", { name: "30 days" }).getAttribute("aria-pressed")).toBe("true");
    const cv = request.mock.calls.filter(([path]) => path.includes("cv-statistics"));
    expect(cv.map(([, , init]) => init?.params?.query)).toEqual([{ days: 30 }]);
  });
});

const widths = (root: HTMLElement, selector: string): number[] =>
  [...root.querySelectorAll<HTMLElement>(selector)].map((bar) => Number.parseFloat(bar.style.width));

describe("CV statistics, the bar scale (v1-47: scaled to the largest in the group)", () => {
  it("scales the tailored pairs and the skills' interview rates to their largest, and leaves the table cells at the rate", async () => {
    await openCv();
    const tailored = screen.getByTestId("usage-cv-tailored");
    // interview pair 34 % / 22 %, offer pair 9 % / 5 %
    const [a, b, c, d] = widths(tailored, "div.h-3\\.5 > div");
    expect([a, c]).toEqual([100, 100]);
    expect(b).toBeCloseTo((22 / 34) * 100, 3);
    expect(d).toBeCloseTo((5 / 9) * 100, 3);
    // the table's rate cells stay width = rate
    expect(widths(tailored, "div.w-\\[72px\\] > div")).toEqual([34, 9, 22, 5]);
    const skills = widths(skillsCard(), "div.w-\\[72px\\] > div");
    expect(skills[0]).toBe(100); // Go, the largest
    expect(skills.at(-1)).toBeCloseTo((0.212 / 0.366) * 100, 2); // PostgreSQL .212 against Go .366 (7 days)
  });

  it("draws no bar for a hidden skill and does not count it toward the largest", async () => {
    await openCv("dominated");
    expect(within(rowOf("React")).getAllByText("—")).toHaveLength(3);
    expect(widths(skillsCard(), "div.w-\\[72px\\] > div")).toHaveLength(6);
  });
});

describe("CV statistics, the skills table", () => {
  it("opens on interview rate, high to low, with the render's accessible name", async () => {
    await openCv();
    expect(skillNames().slice(0, 3)).toEqual(["Go", "Kubernetes", "AWS"]);
    const heads = within(skillsCard()).getAllByRole("columnheader");
    expect(heads.map((h) => h.getAttribute("aria-sort"))).toEqual([null, null, null, "descending", null]);
    expect(within(skillsCard()).getByRole("button", { name: "Interview rate, sorted high to low" })).toBeTruthy();
  });

  it("sorts each column on its first click (text A to Z, numbers high to low) and reverses on the second", async () => {
    const user = await openCv();
    const sortBy = async (name: string): Promise<string | null | undefined> => {
      const column = within(skillsCard())
        .getAllByRole("columnheader")
        .find((h) => h.textContent === name);
      if (!column) throw new Error(`no column ${name}`);
      await user.click(within(column).getByRole("button"));
      return sortedHead()?.getAttribute("aria-sort");
    };
    expect(await sortBy("Skill")).toBe("ascending");
    expect(skillNames()[0]).toBe("AWS");
    expect(await sortBy("Skill")).toBe("descending");
    expect(skillNames()[0]).toBe("TypeScript");
    expect(await sortBy("People")).toBe("descending");
    expect(skillNames()[0]).toBe("Python");
    expect(await sortBy("People")).toBe("ascending");
    expect(skillNames()[0]).toBe("Kubernetes");
    expect(await sortBy("Applied")).toBe("descending");
    expect(await sortBy("vs average")).toBe("descending");
    expect(skillNames()[0]).toBe("Go");
    expect(await sortBy("vs average")).toBe("ascending");
    expect(skillNames()[0]).toBe("PostgreSQL");
  });
});

describe("CV statistics, the states", () => {
  it.each(["few", "empty"])("%s: only the not-enough card, and no number under 20", async (variant) => {
    await openCv(variant, "Not enough people yet");
    const text = panel().textContent;
    expect(text).toContain("fewer than 20");
    expect(text).toContain(
      "people have agreed to CV statistics. Figures show once at least 20 have, so no one can be singled out.",
    );
    expect(screen.queryByRole("note")).toBeNull();
    // the only numbers on the page are k, the range and the date of the last update
    const numbers = text.replace("last 7 days", "").replace("last update Dec 22", "").match(/\d+/g) ?? [];
    expect(numbers.length).toBeGreaterThan(0);
    expect(numbers.every((n) => n === "20")).toBe(true);
    expect(screen.queryByTestId("usage-cv-skills")).toBeNull();
  });

  it("applicants under k: the people are shown, job figures are chips or dashes, bars are empty, tables have no rows", async () => {
    await openCv("applicantsUnderK");
    expect(screen.getByText(/^64\s+people have agreed/)).toBeTruthy();
    const results = screen.getByTestId("usage-cv-results");
    expect(results.querySelectorAll("[title^='Hidden to protect privacy']")).toHaveLength(3);
    for (const bar of results.querySelectorAll<HTMLElement>(".bg-accent")) expect(bar.style.width).toBe("0%");
    expect(within(skillsCard()).getAllByRole("row")).toHaveLength(1); // the header only
    expect(within(screen.getByTestId("usage-cv-roles")).getAllByRole("row")).toHaveLength(1);
    expect(
      screen.getByText("Groups under 20 people are hidden, so no one can be singled out from their CV."),
    ).toBeTruthy();
  });

  it("dominated: the row's job figures are dashes with the reason, and it sorts last", async () => {
    await openCv("dominated");
    const dashes = within(rowOf("React")).getAllByText("—");
    expect(dashes).toHaveLength(3);
    expect(dashes[0]?.getAttribute("title")).toBe("Hidden: one person makes up most of this group’s applications");
    expect(skillNames().at(-1)).toBe("React");
  });

  it("paired: the tailored rows and a skill are dashes with the general reason", async () => {
    await openCv("paired");
    const reason = "Hidden so a smaller group can’t be worked out from the other figures";
    const tailored = screen.getByTestId("usage-cv-tailored");
    expect(tailored.querySelectorAll(`[title='${reason}']`)).toHaveLength(6);
    expect(within(rowOf("PostgreSQL")).getAllByText("—")).toHaveLength(3);
  });

  it("a failure shows the error card, not the figures", async () => {
    await openCv("error", "Couldn’t load the figures");
    expect(screen.queryByTestId("usage-cv-skills")).toBeNull();
  });
});
