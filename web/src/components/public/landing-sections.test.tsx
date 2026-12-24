// F19/C-003/C-004 for the landing sections below the hero: the example slots (the chat card's two jobs and
// the "Every source shown" job card) hold illustrative content only, and the two public-page scanners that
// guard the build (check-no-job-text and check-fixture-leakage, run as the CLIs the build runs) fail when a
// real job title or a data-sample company is put into each slot. The scanners are run as separate processes,
// like their own tests do (Node's TypeScript runner needs the ".ts" extension tsc rejects in an import).
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { renderToStaticMarkup } from "react-dom/server";
import { afterAll, describe, expect, it } from "vitest";

import { type Locale, SUPPORTED_LOCALES as LOCALES } from "@/i18n/locales";
import { generatedDate } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { LANDING_COUNTRY_COUNT, landingStripView } from "@/lib/country-stats/live-views";

import { LandingConnectAi } from "./landing-connect-ai";
import { LiveLandingCountries } from "./landing-countries";
import { LandingFaq } from "./landing-faq";
import { LandingFinalCta } from "./landing-final-cta";
import { LandingHero } from "./landing-hero";
import { LandingHowItWorks } from "./landing-how-it-works";
import { LandingSourcesStrip } from "./landing-sources";
import { LandingWhy } from "./landing-why";
import { SectionHeading } from "./section-heading";

const scripts = resolve(dirname(fileURLToPath(import.meta.url)), "../../../scripts");
const tmpRoot = mkdtempSync(join(tmpdir(), "landing-sections-"));
afterAll(() => {
  rmSync(tmpRoot, { recursive: true, force: true });
});

function landingMarkup(locale: Locale): string {
  return renderToStaticMarkup(
    <>
      <LandingSourcesStrip locale={locale} />
      <LandingHowItWorks locale={locale} />
      <LandingConnectAi locale={locale} />
      <LandingWhy locale={locale} />
      <LiveLandingCountries
        locale={locale}
        build={landingStripView(countriesFile(), locale)}
        generated={generatedDate()}
      />
      <LandingFaq locale={locale} />
      <LandingFinalCta locale={locale} />
    </>,
  );
}

/** Writes the markup as one page and runs both public-page scanners on it. */
function scan(name: string, html: string): { jobText: number | null; leakage: number | null; stderr: string } {
  const dir = join(tmpRoot, name);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is a temp folder this test made, named by the test.
  mkdirSync(dir, { recursive: true });
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- same temp folder.
  writeFileSync(join(dir, "landing.html"), html);
  const run = (script: string): { status: number | null; stderr: string } => {
    const result = spawnSync(process.execPath, [join(scripts, script), dir], { encoding: "utf8" });
    return { status: result.status, stderr: result.stderr };
  };
  const jobText = run("check-no-job-text.ts");
  const leakage = run("check-fixture-leakage.ts");
  return { jobText: jobText.status, leakage: leakage.status, stderr: jobText.stderr + leakage.stderr };
}

/** Replaces the first `from` after `after` (the slot's own section), so each slot is mutated alone. */
function putInSlot(html: string, after: string, from: string, to: string): string {
  const start = html.indexOf(after);
  expect(start, `section marker ${after}`).toBeGreaterThanOrEqual(0);
  const at = html.indexOf(from, start);
  expect(at, `slot text "${from}" after ${after}`).toBeGreaterThan(start);
  return html.slice(0, at) + to + html.slice(at + from.length);
}

/** The whole landing in page order, hero first (the page's own component order). */
function fullLandingMarkup(locale: Locale): string {
  return renderToStaticMarkup(<LandingHero locale={locale} />) + landingMarkup(locale);
}

// FR-004 / FR-005: every marked block, in document order, as "section index:type:delay".
// Sections: 0 hero, 1 sources, 2 how it works, 3 AI assistant, 4 why, 5 countries, 6 FAQ, 7 final CTA.
function expectedReveals(): string[] {
  const shown = Math.min(landingStripView(countriesFile(), "en").cards.length, LANDING_COUNTRY_COUNT);
  return [
    ...[0, 100, 200, 300, 400].map((d) => `0:up:${String(d)}`),
    "0:fade:250",
    "1:up:0",
    "2:right:0",
    ...[120, 220, 320].map((d) => `2:up:${String(d)}`),
    "3:right:0",
    "3:up:150",
    "4:right:0",
    ...[120, 220, 320, 420].map((d) => `4:up:${String(d)}`),
    "5:right:0",
    // Every country card and then the "+ N more" card.
    ...Array.from({ length: shown + 1 }, (_, i) => `5:up:${String(Math.min(120 + 100 * i, 520))}`),
    "6:right:0",
    ...[100, 180, 260, 340].map((d) => `6:up:${String(d)}`),
    "7:up:0",
  ];
}

describe("landing reveal marks (FR-004, FR-005)", () => {
  it.each(LOCALES)("%s: every marked block has the type and delay of the spec, in document order", (locale) => {
    const doc = new DOMParser().parseFromString(fullLandingMarkup(locale), "text/html");
    const sections = [...doc.querySelectorAll("section")];
    const marks = [...doc.querySelectorAll<HTMLElement>("[data-reveal]")].map((el) => {
      const section = el.closest("section");
      const index = section === null ? -1 : sections.indexOf(section);
      const delay = parseInt(el.style.getPropertyValue("--reveal-delay"), 10);
      return `${String(index)}:${el.dataset["reveal"] ?? ""}:${String(delay)}`;
    });
    expect(marks).toEqual(expectedReveals());
  });

  // FR-005: only the landing marks its headings; a heading used anywhere else carries no mark unless asked.
  it("a section heading carries no reveal mark unless its caller asks for one", () => {
    const bare = new DOMParser().parseFromString(
      renderToStaticMarkup(<SectionHeading eyebrow="Eyebrow" heading="Heading" />),
      "text/html",
    );
    expect(bare.querySelector("[data-reveal]")).toBeNull();
    expect(bare.body.innerHTML).not.toContain("--reveal-delay");
    const marked = new DOMParser().parseFromString(
      renderToStaticMarkup(<SectionHeading eyebrow="Eyebrow" heading="Heading" reveal="right" />),
      "text/html",
    );
    expect(marked.querySelector("[data-reveal='right']")).not.toBeNull();
  });

  it("the countries dot map is not inside a marked block", () => {
    const doc = new DOMParser().parseFromString(fullLandingMarkup("en"), "text/html");
    const map = doc.querySelector("#countries > svg");
    expect(map).not.toBeNull();
    expect(map?.closest("[data-reveal]")).toBeNull();
  });
});

describe("landing sections below the hero", () => {
  it.each(LOCALES)("%s: pass both public-page scanners", (locale) => {
    const result = scan(`clean-${locale}`, landingMarkup(locale));
    expect(result, result.stderr).toMatchObject({ jobText: 0, leakage: 0 });
  });

  it("en: the example slots are where the mutation tests below expect them", () => {
    const html = landingMarkup("en");
    expect(html).toContain("Backend role");
    expect(html).toContain("Company A");
    expect(html).toContain("Data role");
    expect(html).toContain("Company H");
  });

  // Each case puts a real value into one slot of the clean markup and expects the scanners to fail.
  const SLOTS = [
    {
      slot: "chat job 1 title",
      after: 'id="ai"',
      from: "1. Backend role",
      to: "1. Senior Backend Engineer",
      scanner: "jobText",
    },
    {
      slot: "chat job 2 title",
      after: 'id="ai"',
      from: "2. Data role",
      to: "2. Staff Data Scientist",
      scanner: "jobText",
    },
    { slot: "chat job 1 company", after: 'id="ai"', from: "Company A", to: "Northwind Software", scanner: "leakage" },
    { slot: "chat job 2 company", after: 'id="ai"', from: "Company H", to: "Quetzal Labs", scanner: "leakage" },
    {
      slot: "job card title",
      after: 'aria-label="Why techlatam"',
      from: "Backend role",
      to: "Senior Backend Engineer",
      scanner: "jobText",
    },
    {
      slot: "job card company",
      after: 'aria-label="Why techlatam"',
      from: "Company A",
      to: "Northwind Software",
      scanner: "leakage",
    },
    {
      slot: "job card link",
      after: 'aria-label="Why techlatam"',
      from: "/en/sign-in",
      to: "/en/jobs/4821",
      scanner: "jobText",
    },
  ] as const;

  it.each(SLOTS)("a real value in the $slot makes the $scanner scanner fail", ({ slot, after, from, to, scanner }) => {
    const result = scan(`mutant-${slot.replaceAll(" ", "-")}`, putInSlot(landingMarkup("en"), after, from, to));
    // eslint-disable-next-line security/detect-object-injection -- scanner is one of two literal keys from the table above.
    expect(result[scanner], result.stderr).toBe(1);
  });

  it.each(LOCALES)("%s: the job card's link goes to Sign in and no link on the sections is a job link", (locale) => {
    const html = landingMarkup(locale);
    const hrefs = [...html.matchAll(/href="([^"]*)"/g)].map((m) => m[1]);
    expect(hrefs).toContain(`/${locale}/sign-in`);
    expect(hrefs.filter((href) => /\/(?:jobs?|vagas?|empleos?)\//i.test(href ?? ""))).toEqual([]);
  });

  it.each(LOCALES)("%s: both mono source tags the design shows are present", (locale) => {
    const html = landingMarkup(locale);
    expect(html).toMatch(/(?:via|vía) Greenhouse/);
    expect(html).toMatch(/(?:source|fuente|fonte): Greenhouse/);
  });
});
