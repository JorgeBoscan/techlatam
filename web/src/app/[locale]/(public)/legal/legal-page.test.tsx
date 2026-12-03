import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Locale } from "@/i18n/locales";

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

  it("marks the current document, not the other one, in the document switcher", () => {
    const doc = loadLegalDocument("privacy", "en");
    render(<LegalPage locale="en" kind="privacy" doc={doc} />);
    expect(screen.getByRole("link", { name: "Privacy policy" }).getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: "Terms" }).getAttribute("aria-current")).toBeNull();
  });
});
