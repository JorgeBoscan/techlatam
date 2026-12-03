import { describe, expect, it } from "vitest";

import { pageMetadata } from "./metadata";

describe("pageMetadata", () => {
  it("builds title, description, robots and canonical+alternates for an ordinary indexable page", () => {
    const meta = pageMetadata({
      locale: "es",
      title: "Preguntas frecuentes",
      description: "Respuestas cortas.",
      pathSuffix: "/faq",
    });
    expect(meta.title).toBe("Preguntas frecuentes");
    expect(meta.description).toBe("Respuestas cortas.");
    expect(meta.robots).toEqual({ index: true, follow: true });
    expect(meta.alternates).toBeDefined();
    const alternates = meta.alternates as { canonical: string; languages: Record<string, string> };
    expect(alternates.canonical).toMatch(/\/es\/faq$/);
    expect(alternates.languages["x-default"]).toMatch(/\/en\/faq$/);
  });

  it("`noindex: true` sets noindex,nofollow and omits canonical/alternates entirely — not a search surface", () => {
    const meta = pageMetadata({
      locale: "en",
      title: "Paused",
      description: "Paused.",
      pathSuffix: "/maintenance",
      noindex: true,
    });
    expect(meta.robots).toEqual({ index: false, follow: false });
    expect(meta.alternates).toBeUndefined();
  });

  it("an explicit `robots` override (the below-threshold country case) keeps alternates when follow is still true", () => {
    const meta = pageMetadata({
      locale: "en",
      title: "Cuba",
      description: "Cuba stats.",
      pathsByLocale: { en: "/en/tech-jobs/cuba", es: "/es/empleos-tecnologia/cuba", pt: "/pt/vagas-tecnologia/cuba" },
      robots: { index: false, follow: true },
    });
    expect(meta.robots).toEqual({ index: false, follow: true });
    expect(meta.alternates).toBeDefined();
  });

  it("never sets openGraph/twitter itself — doing so would replace, not merge with, the shared one `(public)/layout.tsx` resolves (see this file's header comment)", () => {
    const meta = pageMetadata({ locale: "en", title: "T", description: "D", pathSuffix: "/x" });
    expect(meta.openGraph).toBeUndefined();
    expect(meta.twitter).toBeUndefined();
  });
});
