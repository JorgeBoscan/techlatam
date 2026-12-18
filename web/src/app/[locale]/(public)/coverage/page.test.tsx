import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";
import { allCountries, COUNTRY_PATH_SEGMENT, type CountryStats, isPublished } from "@/lib/country-stats";
import { loadCoverage } from "@/lib/country-stats/coverage";

import emptyData from "../../../../../fixtures/coverage.empty.json";
import coverageData from "../../../../../fixtures/coverage.json";
import { CoveragePageContent } from "./content";

// The one build test of the Coverage page (SC-001, SC-004): every number on the page is a number in the fixture, in
// all three languages; a published country links and the others don't; and no job text, link or board host reaches
// the page. No @testing-library/jest-dom (not installed): plain queries, as the country page's test does.

const data = loadCoverage(coverageData);
const empty = loadCoverage(emptyData);

/** Hosts of the boards and ATS sites the site reads (a link to any of them on a public page is a leak). */
const SOURCE_HOSTS = [
  "getonbrd.com",
  "himalayas.app",
  "remoteok.com",
  "jobicy.com",
  "arbeitnow.com",
  "greenhouse.io",
  "lever.co",
  "ashbyhq.com",
];

/** A country's name and page path in one language (locale is a closed union, never external input). */
function nameOf(country: CountryStats, locale: Locale): string {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union.
  return country.names[locale];
}

function pathOf(country: CountryStats, locale: Locale): string {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union.
  return `/${locale}/${COUNTRY_PATH_SEGMENT[locale]}/${country.slugs[locale]}`;
}

function renderPage(locale: Locale, file = data): HTMLElement {
  return render(<CoveragePageContent locale={locale} data={file} />).container;
}

/** The list inside the card with this heading. */
function listUnder(heading: string): HTMLElement {
  const card = screen.getByRole("heading", { level: 2, name: heading }).closest("section");
  if (card === null) {
    throw new Error(`no card for "${heading}"`);
  }
  return card;
}

describe.each(SUPPORTED_LOCALES)("CoveragePageContent in %s", (locale) => {
  it("shows the file's total, every board and every company with its count", () => {
    renderPage(locale);
    const n = (value: number): string => formatNumber(locale, value);
    expect(screen.getByText(n(data.total_open_jobs))).toBeTruthy();

    const boards = within(listUnder(t(locale, "coverage", "boards.heading")));
    for (const board of data.boards) {
      const row = boards.getByText(data.boardName(board.key)).closest("li");
      expect(row?.textContent).toContain(tPlural(locale, "coverage", "boards.jobsCount", board.open_jobs));
    }

    // The scroll box holds every company once (the phone list is the same names again, hidden from 641 px up).
    const box = within(screen.getByRole("region", { name: t(locale, "coverage", "companies.scrollLabel") }));
    expect(box.getAllByRole("listitem")).toHaveLength(data.companies.length);
    for (const company of data.companies) {
      const row = box.getByText(company.name).closest("li");
      expect(row?.textContent).toContain(tPlural(locale, "coverage", "companies.jobsCount", company.open_jobs));
    }
  });

  it("links a published country to its page in the same language, and no other country", () => {
    renderPage(locale);
    const list = within(listUnder(t(locale, "coverage", "countries.heading")));
    const listed = allCountries().filter((c) => c.eligible_jobs > 0);
    expect(list.getAllByRole("listitem")).toHaveLength(listed.length);
    for (const country of listed) {
      const name = nameOf(country, locale);
      const link = list.queryAllByRole("link").find((a) => a.textContent.startsWith(name)) ?? null;
      if (isPublished(country)) {
        expect(link?.getAttribute("href")).toBe(pathOf(country, locale));
      } else {
        expect(link).toBeNull();
        expect(list.getByText(name)).toBeTruthy();
      }
    }
    // A country with no eligible job is not listed at all.
    for (const country of allCountries().filter((c) => c.eligible_jobs === 0)) {
      expect(list.queryByText(nameOf(country, locale))).toBeNull();
    }
  });
});

describe("CoveragePageContent: no job text, link or board host (F19, C-006)", () => {
  it.each(SUPPORTED_LOCALES)("%s: every link stays on the site, nothing names a host, no image", (locale) => {
    const page = renderPage(locale);
    for (const a of page.querySelectorAll("a")) {
      const href = a.getAttribute("href") ?? "";
      expect(href === `/${locale}` || href.startsWith(`/${locale}/`)).toBe(true);
    }
    expect(page.innerHTML).not.toMatch(/https?:/i);
    for (const host of SOURCE_HOSTS) {
      expect(page.innerHTML).not.toContain(host);
    }
    expect(page.querySelectorAll("img, svg")).toHaveLength(0);
    // Boards are named from the Sources page's list, nothing else.
    const names = within(listUnder(t(locale, "coverage", "boards.heading"))).getAllByRole("listitem");
    expect(names.map((li) => li.querySelector("span")?.textContent)).toEqual(
      data.boards.map((b) => data.boardName(b.key)),
    );
  });

  it("refuses a file that carries a job title, link or id (the shape has no field for one)", () => {
    const withTitle = { ...coverageData, companies: [{ ...coverageData.companies[0], title: "Senior Engineer" }] };
    expect(() => loadCoverage(withTitle)).toThrow(/companies\[0\]\.title/);
    const withUrl = { ...coverageData, boards: [{ ...coverageData.boards[0], url: "https://example.test/job/1" }] };
    expect(() => loadCoverage(withUrl)).toThrow(/boards\[0\]\.url/);
  });
});

describe("CoveragePageContent on a phone (no JavaScript)", () => {
  it("shows the first 10 companies, and a native details holds the rest behind Show all (N)", () => {
    const page = renderPage("en");
    const details = page.querySelector("details");
    const phone = details?.parentElement;
    if (!details || !phone) {
      throw new Error("the phone list has no details element");
    }
    const summary = within(details).getByText(`Show all (${String(data.companies.length)})`);
    expect(summary.closest("summary")).not.toBeNull();
    expect(details.open).toBe(false);
    expect(within(details).getAllByRole("listitem")).toHaveLength(data.companies.length - 10);
    expect(phone.querySelectorAll(":scope > ul > li")).toHaveLength(10);
  });
});

describe("CoveragePageContent when there is nothing to show", () => {
  it.each(SUPPORTED_LOCALES)("%s: the message and the calls to action, no stats and no lists", (locale) => {
    const page = renderPage(locale, empty);
    expect(screen.getByText(t(locale, "coverage", "empty.body"))).toBeTruthy();
    expect(screen.getByRole("link", { name: t(locale, "countries", "cta.signIn") })).toBeTruthy();
    expect(screen.getByRole("link", { name: t(locale, "countries", "cta.connectAi") })).toBeTruthy();
    expect(page.querySelectorAll("ul, table, details")).toHaveLength(0);
    expect(screen.queryByRole("region")).toBeNull();
    expect(screen.queryByText(t(locale, "coverage", "stats.total.label"))).toBeNull();
  });

  // Maintainer, 2026-12-05: with no figures there is no "last update" to show; "Updated daily" stays.
  it.each(SUPPORTED_LOCALES)("%s: says it updates daily but shows no last-update date", (locale) => {
    const page = renderPage(locale, empty);
    expect(screen.getByText(t(locale, "coverage", "updatedNoDate"))).toBeTruthy();
    const date = t(locale, "coverage", "updated", { date: "\u0000" }).split("\u0000")[0];
    expect(page.textContent).not.toContain(date);
  });

  it("says what the English page says", () => {
    renderPage("en", empty);
    expect(screen.getByText("We're still gathering coverage. Check back after the next daily update.")).toBeTruthy();
  });
});

// v1-35 FR-008: the Quality page is reached from here (the footer stays as it is), in both states, in every language.
describe("CoveragePageContent links to the Quality page", () => {
  it.each(SUPPORTED_LOCALES)("%s: one link to this language's quality page, 44 px high", (locale) => {
    for (const file of [data, empty]) {
      const { container, unmount } = render(<CoveragePageContent locale={locale} data={file} />);
      const link = within(container).getByRole("link", { name: t(locale, "quality", "coverageLink") });
      expect(link.getAttribute("href")).toBe(`/${locale}/quality`);
      expect(link.className).toContain("min-h-11");
      unmount();
    }
  });
});
