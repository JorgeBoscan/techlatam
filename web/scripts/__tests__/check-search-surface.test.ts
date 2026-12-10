import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import {
  checkHreflangReciprocity,
  checkSitemapRobotsConsistency,
  checkStructuredData,
  checkTitleDescriptionUniqueness,
  parseSitemapPathnames,
  readRobotsMeta,
} from "../check-search-surface";

let dir: string | undefined;

function makeDir(): string {
  dir = mkdtempSync(join(tmpdir(), "search-surface-"));
  return dir;
}

function write(base: string, relPath: string, content: string): void {
  const full = join(base, relPath);
  const fullDir = full.slice(0, full.lastIndexOf("/"));
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- fullDir/full are built only from this test file's own fixed, hardcoded relative paths, never external input.
  mkdirSync(fullDir, { recursive: true });
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
  writeFileSync(full, content, "utf8");
}

function jsonLdScriptTag(json: string): string {
  return `<script type="application/ld+json">${json}</script>`;
}

function page(robots: string | undefined, jsonLd: string[] = []): string {
  const robotsTag = robots !== undefined ? `<meta name="robots" content="${robots}"/>` : "";
  const scripts = jsonLd.map(jsonLdScriptTag).join("");
  return `<html><head><title>t</title>${robotsTag}${scripts}</head><body>ok</body></html>`;
}

/** A page carrying the canonical + hreflang tags `checkHreflangReciprocity`/`checkTitleDescriptionUniqueness` read — `alternates` excludes `x-default` deliberately, same as the production reader. */
function seoPage(opts: {
  canonical: string;
  title: string;
  description: string;
  alternates: Record<string, string>;
}): string {
  const links = Object.entries(opts.alternates)
    .map(([hreflang, href]) => `<link rel="alternate" hrefLang="${hreflang}" href="${href}"/>`)
    .join("");
  return `<html><head><link rel="canonical" href="${opts.canonical}"/>${links}<title>${opts.title}</title><meta name="description" content="${opts.description}"/></head><body>ok</body></html>`;
}

const ORG = JSON.stringify({ "@context": "https://schema.org", "@type": "Organization", name: "techlatam" });
const SITE = JSON.stringify({ "@context": "https://schema.org", "@type": "WebSite", name: "techlatam" });
const APP = JSON.stringify({ "@context": "https://schema.org", "@type": "WebApplication", name: "techlatam" });
const JOB = JSON.stringify({
  "@context": "https://schema.org",
  "@type": "JobPosting",
  title: "Senior Widget Engineer",
});

afterEach(() => {
  if (dir !== undefined) {
    rmSync(dir, { recursive: true, force: true });
    dir = undefined;
  }
});

describe("parseSitemapPathnames / readRobotsMeta", () => {
  it("extracts pathnames from <loc> entries, ignoring the origin", () => {
    const xml = `<urlset><url><loc>https://techlatam.dev/en/faq</loc></url><url><loc>https://techlatam.dev/es</loc></url></urlset>`;
    expect(parseSitemapPathnames(xml)).toEqual(["/en/faq", "/es"]);
  });

  it("reads index/follow from a robots meta tag", () => {
    expect(readRobotsMeta(page("noindex, follow"))).toEqual({ index: false, follow: true });
    expect(readRobotsMeta(page("index, follow"))).toEqual({ index: true, follow: true });
  });

  it("returns undefined when the page has no robots meta tag at all", () => {
    expect(readRobotsMeta(page(undefined))).toBeUndefined();
  });
});

describe("checkSitemapRobotsConsistency", () => {
  it("passes a clean build: every sitemap URL is indexable, and no noindex page is in the sitemap", () => {
    const base = makeDir();
    write(base, "sitemap.xml", `<urlset><url><loc>https://techlatam.dev/en/faq</loc></url></urlset>`);
    write(base, "en/faq.html", page("index, follow"));
    write(base, "en/connect.html", page("noindex, nofollow"));
    expect(checkSitemapRobotsConsistency(base)).toEqual([]);
  });

  it("FAILS when the sitemap lists a page that is noindex", () => {
    const base = makeDir();
    write(base, "sitemap.xml", `<urlset><url><loc>https://techlatam.dev/en/connect</loc></url></urlset>`);
    write(base, "en/connect.html", page("noindex, nofollow"));
    const violations = checkSitemapRobotsConsistency(base);
    // Both directions of the assertion fire on this single-page case
    // (it's noindex AND listed) — intentionally redundant, see T055.
    expect(violations.length).toBeGreaterThan(0);
    expect(violations.every((v) => v.reason.includes("noindex"))).toBe(true);
  });

  it("FAILS when a noindex page is still present in the sitemap (reverse direction)", () => {
    const base = makeDir();
    // A below-threshold country page: noindex but still follow — must still be caught if it leaks into the sitemap.
    write(base, "sitemap.xml", `<urlset><url><loc>https://techlatam.dev/en/tech-jobs/cuba</loc></url></urlset>`);
    write(base, "en/tech-jobs/cuba.html", page("noindex, follow"));
    const violations = checkSitemapRobotsConsistency(base);
    expect(violations.length).toBeGreaterThan(0);
    expect(violations.some((v) => v.reason.includes("still lists it") || v.reason.includes("is noindex"))).toBe(true);
  });
});

describe("checkStructuredData", () => {
  it("passes a clean build with the positive control satisfied and no JobPosting", () => {
    const base = makeDir();
    write(base, "en.html", page("index, follow", [ORG, SITE, APP]));
    write(base, "en/faq.html", page("index, follow", [ORG, SITE]));
    expect(checkStructuredData(base)).toEqual([]);
  });

  it("FAILS on a JobPosting type anywhere in the build, naming the file", () => {
    const base = makeDir();
    write(base, "en.html", page("index, follow", [ORG, SITE, APP]));
    write(base, "en/leaked.html", page("index, follow", [JOB]));
    const violations = checkStructuredData(base);
    expect(violations.some((v) => v.reason.includes("JobPosting") && v.file.includes("leaked.html"))).toBe(true);
  });

  it("FAILS the positive control when the build has no structured data at all — a silent pass would mean the parser read nothing, not that JobPosting is absent", () => {
    const base = makeDir();
    write(base, "en.html", page("index, follow"));
    const violations = checkStructuredData(base);
    expect(violations.some((v) => v.reason.includes("Organization"))).toBe(true);
    expect(violations.some((v) => v.reason.includes("WebSite"))).toBe(true);
    expect(violations.some((v) => v.reason.includes("WebApplication"))).toBe(true);
  });

  it("FAILS on a third-party <script src>, allows the two same-origin scripts", () => {
    const base = makeDir();
    const html = page("index, follow", [ORG, SITE, APP]).replace(
      "<body>ok</body>",
      '<body><script src="/theme-init.js"></script><script src="/_next/static/chunks/a.js"></script><script src="https://evil.example/analytics.js"></script>ok</body>',
    );
    write(base, "en.html", html);
    const violations = checkStructuredData(base);
    expect(violations.some((v) => v.reason.includes("evil.example"))).toBe(true);
    expect(violations.some((v) => v.reason.includes("theme-init"))).toBe(false);
    expect(violations.some((v) => v.reason.includes("_next"))).toBe(false);
  });
});

const EN_ES = {
  en: { canonical: "https://techlatam.dev/en/faq", title: "FAQ (en)", description: "FAQ description (en)" },
  es: { canonical: "https://techlatam.dev/es/faq", title: "FAQ (es)", description: "FAQ description (es)" },
};

/** Writes `en/faq.html` + `es/faq.html` as a healthy, mutually-reciprocal pair — the shape every assertion below starts from before breaking one thing at a time. */
function writeReciprocalPair(base: string): void {
  const alternates = { en: EN_ES.en.canonical, es: EN_ES.es.canonical };
  write(base, "en/faq.html", seoPage({ ...EN_ES.en, alternates }));
  write(base, "es/faq.html", seoPage({ ...EN_ES.es, alternates }));
}

describe("checkHreflangReciprocity", () => {
  it("passes a clean, mutually-reciprocal pair", () => {
    const base = makeDir();
    writeReciprocalPair(base);
    expect(checkHreflangReciprocity(base)).toEqual([]);
  });

  it("FAILS a dangling alternate: hrefLang points at a page absent from the export", () => {
    const base = makeDir();
    const alternates = { en: EN_ES.en.canonical, es: "https://techlatam.dev/es/does-not-exist" };
    write(base, "en/faq.html", seoPage({ ...EN_ES.en, alternates }));
    const violations = checkHreflangReciprocity(base);
    expect(violations.some((v) => v.reason.includes("dangling alternate"))).toBe(true);
  });

  it("FAILS broken reciprocity: one hrefLang points at a page that does not list it back", () => {
    const base = makeDir();
    writeReciprocalPair(base);
    // es/faq now points its own "en" alternate somewhere else — en/faq's
    // alternate set no longer matches what es/faq lists back.
    write(
      base,
      "es/faq.html",
      seoPage({ ...EN_ES.es, alternates: { en: "https://techlatam.dev/en/other", es: EN_ES.es.canonical } }),
    );
    const violations = checkHreflangReciprocity(base);
    expect(violations.some((v) => v.reason.includes("reciprocity broken"))).toBe(true);
  });
});

describe("checkTitleDescriptionUniqueness", () => {
  it("passes when every page's title and description are unique", () => {
    const base = makeDir();
    writeReciprocalPair(base);
    expect(checkTitleDescriptionUniqueness(base)).toEqual([]);
  });

  it("lets `/` (index.html) repeat the en landing's title and description, but nothing else", () => {
    const base = makeDir();
    writeReciprocalPair(base);
    write(base, "en.html", seoPage({ ...EN_ES.en, title: "Landing", description: "Landing text", alternates: {} }));
    write(base, "index.html", seoPage({ ...EN_ES.en, title: "Landing", description: "Landing text", alternates: {} }));
    expect(checkTitleDescriptionUniqueness(base)).toEqual([]);
    write(base, "index.html", seoPage({ ...EN_ES.es, canonical: "https://techlatam.dev/", alternates: {} }));
    expect(checkTitleDescriptionUniqueness(base).length).toBeGreaterThan(0);
  });

  it("FAILS a duplicate <title> shared across two pages, naming both files", () => {
    const base = makeDir();
    writeReciprocalPair(base);
    write(base, "es/faq.html", seoPage({ ...EN_ES.es, title: EN_ES.en.title, alternates: {} }));
    const violations = checkTitleDescriptionUniqueness(base);
    expect(
      violations.some(
        (v) =>
          v.reason.includes("duplicate <title>") && v.file.includes("en/faq.html") && v.file.includes("es/faq.html"),
      ),
    ).toBe(true);
  });

  it("FAILS a duplicate description shared across two pages, naming both files", () => {
    const base = makeDir();
    writeReciprocalPair(base);
    write(base, "es/faq.html", seoPage({ ...EN_ES.es, description: EN_ES.en.description, alternates: {} }));
    const violations = checkTitleDescriptionUniqueness(base);
    expect(
      violations.some(
        (v) =>
          v.reason.includes("duplicate description") &&
          v.file.includes("en/faq.html") &&
          v.file.includes("es/faq.html"),
      ),
    ).toBe(true);
  });
});
