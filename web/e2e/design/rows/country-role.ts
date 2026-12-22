import type { Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/CountryRole.dc.html. Mexico x design has four salary bands; Brazil x design has too few US$
// salaries (the render's `salaryHidden` state); Chile x design is the sparse state (6 jobs, no companies); Brazil in es
// and pt check the longer text of the other two languages.
const goto =
  (path: string): ((page: Page) => Promise<void>) =>
  async (page) => {
    await page.goto(path);
  };

const row: ScreenRow = {
  screen: "country-role",
  design: "CountryRole.dc.html",
  checklist: "CountryRole.md",
  reference: "CountryRole.png",
  route: "/en/tech-jobs/mexico/design",
  states: [
    { name: "default" },
    { name: "salary-hidden", prepare: goto("/en/tech-jobs/brazil/design") },
    { name: "few-jobs", prepare: goto("/en/tech-jobs/chile/design") },
    { name: "es", prepare: goto("/es/empleos-tecnologia/brasil/diseno") },
    { name: "pt", prepare: goto("/pt/vagas-tecnologia/brasil/design") },
  ],
};

export default row;
