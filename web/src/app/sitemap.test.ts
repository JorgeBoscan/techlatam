import { describe, expect, it } from "vitest";

import { absoluteUrl } from "@/lib/seo/site";

import sitemap from "./sitemap";

const urls = (): string[] => sitemap().map((e) => e.url);

describe("sitemap: country by job type pages (FR-006)", () => {
  it("lists a published page in every locale, with the figures file's date", () => {
    const entries = sitemap();
    for (const path of [
      "/en/tech-jobs/mexico/design",
      "/es/empleos-tecnologia/mexico/diseno",
      "/pt/vagas-tecnologia/mexico/design",
    ]) {
      expect(entries.find((e) => e.url === absoluteUrl(path))?.lastModified).toBe("2026-11-30");
    }
  });

  it("leaves out Chile x design (6 jobs, below min_jobs) in every locale", () => {
    const all = urls();
    for (const path of [
      "/en/tech-jobs/chile/design",
      "/es/empleos-tecnologia/chile/diseno",
      "/pt/vagas-tecnologia/chile/design",
    ]) {
      expect(all).not.toContain(absoluteUrl(path));
    }
  });

  it("lists exactly the published pairs: a country page it lists does not drag its small job types along", () => {
    const rolePages = urls().filter((u) => /\/(tech-jobs|empleos-tecnologia|vagas-tecnologia)\/[^/]+\/[^/]+$/.test(u));
    // Mexico: engineering 32, data 20 and design 52 reach min_jobs (20); Brazil: engineering, data, product and design.
    // Colombia and Argentina have no job type at 20. Three locales each.
    expect(rolePages).toHaveLength((3 + 4) * 3);
  });
});
