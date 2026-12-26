import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Locale } from "@/i18n/locales";

import {
  PHONE_BODY_CELL_CLASS,
  PHONE_ROW_CLASS,
  PHONE_TABLE_CLASS,
  PHONE_TBODY_CLASS,
  PHONE_THEAD_CLASS,
  PHONE_TITLE_CELL_CLASS,
} from "../phone-cards";
import { LegalPage, loadLegalDocument } from "./legal-page";

// Proves the WP's hard constraint ("never duplicate legal text into a
// component") the other way round: the page must render exactly what
// `web/content/legal/*.md` says, not a paraphrase. Each phrase below is
// copied from the real file, not from this test's memory of it — if the
// content file's wording ever changes, this test (not a paraphrase of
// it) is what would need updating, which is the point.
const DISTINCTIVE_PHRASE: Record<Locale, { privacy: string; terms: string }> = {
  en: {
    privacy: "We never store your CV file, its full text or your contact details.",
    terms: "We don't apply for you.",
  },
  es: {
    privacy: "Nunca guardamos tu CV, su texto completo ni tus datos de contacto.",
    terms: "No postulamos por ti.",
  },
  pt: {
    privacy: "Nunca guardamos o arquivo do seu currículo, o texto completo dele nem os seus dados de contato.",
    terms: "Não nos candidatamos por você.",
  },
};

// The "Last updated" paragraph, found through its English link (the same one in every locale).
function lastUpdatedLine(): HTMLElement {
  const line = screen.getByRole("link", { name: "English" }).closest("p");
  if (!line) throw new Error("the language links are not inside a paragraph");
  return line;
}

describe("LegalPage", () => {
  it.each(["en", "es", "pt"] as const)("renders the real privacy.%s.md content, not a paraphrase of it", (locale) => {
    const doc = loadLegalDocument("privacy", locale);
    render(<LegalPage locale={locale} kind="privacy" doc={doc} />);
    // A broken content pipeline (wrong file, wrong locale, an empty
    // read) fails this exactly where a paraphrase in the component
    // would not: the phrase only exists if the real file was read.
    // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union from the `it.each` array above, never external input.
    expect(screen.getByText(DISTINCTIVE_PHRASE[locale].privacy)).toBeTruthy();
  });

  it.each(["en", "es", "pt"] as const)("renders the real terms.%s.md content, not a paraphrase of it", (locale) => {
    const doc = loadLegalDocument("terms", locale);
    render(<LegalPage locale={locale} kind="terms" doc={doc} />);
    // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union from the `it.each` array above, never external input.
    expect(screen.getByText(DISTINCTIVE_PHRASE[locale].terms)).toBeTruthy();
  });

  it("renders every level-2 heading as a section-nav anchor link, so in-page navigation always matches the document", () => {
    const doc = loadLegalDocument("privacy", "en");
    render(<LegalPage locale="en" kind="privacy" doc={doc} />);
    const sections = doc.blocks.filter((block) => block.kind === "heading" && block.level === 2);
    expect(sections.length).toBeGreaterThan(0);
    for (const section of sections) {
      if (section.kind !== "heading") {
        continue;
      }
      const label = section.text.map((run) => run.value).join("");
      expect(screen.getByRole("link", { name: label }).getAttribute("href")).toBe(`#${section.id}`);
    }
  });

  it("marks the current document, not the other one, in the pill row", () => {
    const doc = loadLegalDocument("privacy", "en");
    render(<LegalPage locale="en" kind="privacy" doc={doc} />);
    expect(screen.getByRole("link", { name: "Privacy policy" }).getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: "Terms of use" }).getAttribute("aria-current")).toBeNull();
  });

  it("has the four pills of Legal.dc.html (two pages, the footer's two mailto links; no page invented) and, v0-40, the GitHub Issues pill beside Support", () => {
    render(<LegalPage locale="en" kind="terms" doc={loadLegalDocument("terms", "en")} />);
    const pills = within(screen.getByRole("navigation", { name: "Legal documents" })).getAllByRole("link");
    expect(pills.map((pill) => [pill.textContent, pill.getAttribute("href")])).toEqual([
      ["Privacy policy", "/en/privacy"],
      ["Terms of use", "/en/terms"],
      ["Remove my company", "mailto:hola@techlatam.dev"],
      ["Support", "mailto:hola@techlatam.dev"],
      ["Report a problem on GitHub Issues", "https://github.com/JorgeBoscan/techlatam/issues"],
    ]);
    expect(screen.getByRole("link", { name: "Terms of use" }).getAttribute("aria-current")).toBe("page");
  });

  it.each([
    ["es", "Reportar un problema en GitHub Issues"],
    ["pt", "Relatar um problema no GitHub Issues"],
  ] as const)("names the GitHub Issues pill in %s", (locale, name) => {
    render(<LegalPage locale={locale} kind="terms" doc={loadLegalDocument("terms", locale)} />);
    expect(screen.getByRole("link", { name }).getAttribute("href")).toBe(
      "https://github.com/JorgeBoscan/techlatam/issues",
    );
  });

  it("groups the text into one section per index entry, each with the id its index link jumps to", () => {
    render(<LegalPage locale="en" kind="privacy" doc={loadLegalDocument("privacy", "en")} />);
    const index = within(screen.getByRole("navigation", { name: "Sections in this document" })).getAllByRole("link");
    const sections = document.querySelectorAll("article > section");
    expect(sections).toHaveLength(index.length);
    expect([...sections].map((section) => section.querySelector("h2")?.id)).toEqual(
      index.map((link) => link.getAttribute("href")?.slice(1)),
    );
  });

  it("has one h1, the document title as Legal.dc.html draws it, and a small Last updated line under it", () => {
    render(<LegalPage locale="en" kind="privacy" doc={loadLegalDocument("privacy", "en")} />);
    const h1s = screen.getAllByRole("heading", { level: 1 });
    expect(h1s.map((h) => h.textContent)).toEqual(["Privacy policy"]);
    expect(screen.getByText("Last updated:").closest("p")?.className).toContain("text-[13px]");
  });

  it.each([
    ["privacy", "en", "/es/privacy"],
    ["terms", "en", "/es/terms"],
    ["privacy", "es", "/es/privacy"],
    ["terms", "pt", "/es/terms"],
  ] as const)("the Last updated line (%s, %s) links the same document in every language", (kind, locale, spanish) => {
    render(<LegalPage locale={locale} kind={kind} doc={loadLegalDocument(kind, locale)} />);
    const line = lastUpdatedLine();
    const links = within(line).getAllByRole("link");
    expect(links.map((link) => [link.textContent, link.getAttribute("href")])).toEqual([
      ["English", `/en/${kind}`],
      ["Español", spanish],
      ["Português", `/pt/${kind}`],
    ]);
    expect(line.textContent).toContain("·");
  });

  // Only the link of the page's own language is marked, and which one follows the
  // locale: all-three-marked and always-English both fail here.
  it.each([
    ["privacy", "en", ["page", null, null]],
    ["terms", "en", ["page", null, null]],
    ["privacy", "es", [null, "page", null]],
    ["terms", "es", [null, "page", null]],
    ["privacy", "pt", [null, null, "page"]],
    ["terms", "pt", [null, null, "page"]],
  ] as const)(
    "the Last updated line (%s, %s) marks only its own language with aria-current",
    (kind, locale, current) => {
      render(<LegalPage locale={locale} kind={kind} doc={loadLegalDocument(kind, locale)} />);
      const line = lastUpdatedLine();
      const links = within(line).getAllByRole("link");
      expect(links.map((link) => link.getAttribute("aria-current"))).toEqual(current);
    },
  );

  // v1-73: on a phone the table is drawn as cards (CSS `display` changes), which drops the implicit table roles in some
  // browsers, so every element carries its role as an attribute. Asserting the attribute (not the implied role) is what
  // keeps a refactor from dropping one silently.
  it.each(["en", "es", "pt"] as const)(
    "the %s privacy tables carry explicit table, rowgroup, row, columnheader and cell roles",
    (locale) => {
      const { container } = render(
        <LegalPage locale={locale} kind="privacy" doc={loadLegalDocument("privacy", locale)} />,
      );
      expect(container.querySelectorAll("table")).toHaveLength(2);
      const expected = {
        table: "table",
        thead: "rowgroup",
        tbody: "rowgroup",
        tr: "row",
        th: "columnheader",
        td: "cell",
      };
      for (const [tag, role] of Object.entries(expected)) {
        const elements = [...container.querySelectorAll(tag)];
        expect(elements.length, tag).toBeGreaterThan(0);
        expect(
          elements.filter((el) => el.getAttribute("role") !== role),
          `${tag} without role="${role}"`,
        ).toEqual([]);
      }
      for (const th of container.querySelectorAll("th")) expect(th.getAttribute("scope")).toBe("col");
    },
  );

  it.each(["en", "es", "pt"] as const)(
    "every body cell of the %s privacy tables names its column in data-label, the phone card's label",
    (locale) => {
      const { container } = render(
        <LegalPage locale={locale} kind="privacy" doc={loadLegalDocument("privacy", locale)} />,
      );
      let cells = 0;
      for (const table of container.querySelectorAll("table")) {
        const heads = [...table.querySelectorAll("th")].map((th) => th.textContent);
        expect(heads.length).toBeGreaterThan(1);
        for (const row of table.querySelectorAll("tbody tr")) {
          const tds = [...row.querySelectorAll("td")];
          expect(tds).toHaveLength(heads.length);
          tds.forEach((td, index) => {
            // eslint-disable-next-line security/detect-object-injection -- index of a numeric forEach over the cells.
            expect(td.getAttribute("data-label")).toBe(heads[index]);
            cells += 1;
          });
        }
      }
      expect(cells).toBeGreaterThan(10);
    },
  );

  // v1-75: the phone-card classes are the shared module's (one source for the legal and the Sources tables), and a title
  // that holds an inline strong is normal weight on a phone so the bold run stands out (the `:has(strong)` rule).
  it("the privacy tables take their phone-card classes from the shared module, with the bold-title rule", () => {
    const { container } = render(<LegalPage locale="en" kind="privacy" doc={loadLegalDocument("privacy", "en")} />);
    const has = (el: Element | null, classes: string): boolean =>
      classes.split(" ").every((name) => el?.classList.contains(name) === true);
    const table = container.querySelector("table");
    expect(has(table, PHONE_TABLE_CLASS)).toBe(true);
    expect(has(container.querySelector("thead"), PHONE_THEAD_CLASS)).toBe(true);
    expect(has(container.querySelector("tbody"), PHONE_TBODY_CLASS)).toBe(true);
    expect(has(container.querySelector("tbody tr"), PHONE_ROW_CLASS)).toBe(true);
    expect(has(container.querySelector("tbody td:first-child"), PHONE_TITLE_CELL_CLASS)).toBe(true);
    expect(has(container.querySelector("tbody td:nth-child(2)"), PHONE_BODY_CELL_CLASS)).toBe(true);
    expect(PHONE_TITLE_CELL_CLASS).toContain("max-[640px]:[&:has(strong)]:font-normal");
    // The inline strong keeps its own weight and colour.
    const bold = container.querySelector("tbody td:first-child strong");
    expect(bold?.className).toBe("font-semibold text-text");
  });

  // The policy must not promise what the service does not do (v1-16): no inactivity deletion, no email, a 6-hour
  // restore window. Banned phrases match whatever the case ("Inactivity", "inactividad", "inatividade").
  it.each([
    ["en", ["12 months", "inactiv", "email (SES)", "service notices", "[7]"], "6 hours"],
    ["es", ["12 meses", "inactiv", "correo (SES)", "avisos del servicio", "[7]"], "6 horas"],
    ["pt", ["12 meses", "inactiv", "inativ", "e-mail (SES)", "avisos do serviço", "[7]"], "6 horas"],
  ] as const)("the %s privacy policy makes no promise the service does not keep", (locale, banned, window) => {
    render(<LegalPage locale={locale} kind="privacy" doc={loadLegalDocument("privacy", locale)} />);
    const text = document.body.textContent;
    const lower = text.toLowerCase();
    for (const phrase of banned) expect(lower).not.toContain(phrase.toLowerCase());
    expect(text).toContain(window);
  });
});
