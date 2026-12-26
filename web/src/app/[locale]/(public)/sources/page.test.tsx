import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PHONE_THEAD_CLASS } from "../phone-cards";
import SourcesPage from "./page";
import { JOB_SOURCES } from "./sources-data";

// Keeps the one comparison that matters (PRD §8.1 vs. the rendered
// page) to a single place: this asserts the rendered table equals
// `sources-data.ts` exactly, and a reviewer compares that one file to
// §8.1 directly (this WP's Test Strategy). It would fail if a source
// were added to the page without the data file (there would be a row
// with no backing entry — impossible by construction here, since the
// table is rendered FROM the array) or, more usefully, if the data file
// grew an entry the page then silently dropped.
describe("SourcesPage", () => {
  it("renders exactly the sources in JOB_SOURCES, as table rows, and nothing else", async () => {
    const page = await SourcesPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    const table = screen.getByRole("table");
    const rows = within(table).getAllByRole("row");
    // Header row + one row per source — proves the count, not just that
    // the first few names happen to appear.
    expect(rows).toHaveLength(JOB_SOURCES.length + 1);
    for (const source of JOB_SOURCES) {
      // `getByRole` itself throws if no match exists — that throw is the assertion.
      within(table).getByRole("rowheader", { name: source.name });
    }
  });

  it("never names a source outside JOB_SOURCES (no §8.4 not-yet-approved or §8.5 excluded source rendered as used)", async () => {
    const page = await SourcesPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    const table = screen.getByRole("table");
    const names = JOB_SOURCES.map((source) => source.name);
    for (const rowheader of within(table).getAllByRole("rowheader")) {
      expect(names).toContain(rowheader.textContent);
    }
  });

  it("never renders a logo image for any source (ARCHITECTURE §12: names only)", async () => {
    const page = await SourcesPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.queryAllByRole("img")).toHaveLength(0);
  });

  it("has exactly the three note cards of Sources.dc.html, and Request removal is the footer's mailto link", async () => {
    render(await SourcesPage({ params: Promise.resolve({ locale: "en" }) }));
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
      "Refreshed daily",
      "What we do not use",
      "Remove my company",
    ]);
    expect(screen.getByRole("link", { name: "Request removal" }).getAttribute("href")).toBe(
      "mailto:hola@techlatam.dev",
    );
  });

  it("credits each job board as the design does, and every company job board the same way", async () => {
    render(await SourcesPage({ params: Promise.resolve({ locale: "en" }) }));
    const credit = (name: string): string | null | undefined =>
      screen.getByRole("rowheader", { name }).closest("tr")?.lastElementChild?.textContent;
    expect(credit("Greenhouse")).toBe("Links to the employer's posting");
    expect(credit("Workday")).toBe("Links to the employer's posting");
    expect(screen.queryByRole("rowheader", { name: "Pinpoint" })).toBeNull();
    expect(credit("Remote OK")).toBe("Link back to Remote OK · remoteok.com");
    expect(credit("Get on Board")).toBe('"via Get on Board", apply there');
  });

  // Remote OK's API terms ask for a followed link back (no nofollow); Himalayas and Jobicy ask for a link too.
  it.each([
    ["remoteok.com", "https://remoteok.com"],
    ["himalayas.app", "https://himalayas.app"],
    ["jobicy.com", "https://jobicy.com"],
  ])("links to %s with a plain, followed link", async (name, href) => {
    render(await SourcesPage({ params: Promise.resolve({ locale: "en" }) }));
    const link = screen.getByRole("link", { name });
    expect(link.getAttribute("href")).toBe(href);
    expect(link.getAttribute("rel")).toBeNull();
  });

  // v1-75: at 640 px and below the table is a list of cards (CSS `display` changes), which drops the implicit table
  // roles in some browsers, so every element carries its role as an attribute (the browser check is in
  // e2e/design/interactions/sources.spec.ts).
  it.each(["en", "es", "pt"] as const)(
    "the %s table carries explicit roles and a data-label per body cell",
    async (locale) => {
      const { container } = render(await SourcesPage({ params: Promise.resolve({ locale }) }));
      const expected = { table: "table", thead: "rowgroup", tbody: "rowgroup", tr: "row" };
      for (const [tag, role] of Object.entries(expected)) {
        const elements = [...container.querySelectorAll(tag)];
        expect(elements.length, tag).toBeGreaterThan(0);
        expect(
          elements.filter((el) => el.getAttribute("role") !== role),
          `${tag} without role="${role}"`,
        ).toEqual([]);
      }
      const heads = [...container.querySelectorAll("thead th")];
      expect(heads).toHaveLength(3);
      for (const th of heads) expect(th.getAttribute("role")).toBe("columnheader");
      const rows = container.querySelectorAll("tbody tr");
      expect(rows).toHaveLength(JOB_SOURCES.length);
      for (const row of rows) {
        const title = row.querySelector("th");
        expect(title?.getAttribute("role")).toBe("rowheader");
        expect(title?.getAttribute("scope")).toBe("row");
        expect(title?.hasAttribute("data-label")).toBe(false);
        const cells = [...row.querySelectorAll("td")];
        expect(cells).toHaveLength(2);
        cells.forEach((td, index) => {
          expect(td.getAttribute("role")).toBe("cell");
          // The label is the column header's own text.
          expect(td.getAttribute("data-label")).toBe(heads[index + 1]?.textContent);
        });
      }
      expect(container.querySelector("caption")?.className).toContain("sr-only");
    },
  );

  it("hides the head row on a phone with the shared visually-hidden class", async () => {
    const { container } = render(await SourcesPage({ params: Promise.resolve({ locale: "en" }) }));
    expect(container.querySelector("thead")?.classList.contains(PHONE_THEAD_CLASS)).toBe(true);
  });
});
