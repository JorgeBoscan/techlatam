import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { t } from "@/i18n/dictionaries";
import { siteOrigin } from "@/lib/seo/site";

import { metadata as callbackMetadata } from "./auth/callback/page";
import { metadata as layoutMetadata } from "./layout";
import { metadata as oauthMetadata } from "./oauth/page";
import RootRedirectPage, { generateMetadata } from "./page";

vi.mock("@/fonts/fonts", () => ({ fontVariableClasses: "" })); // next/font needs the Next compiler
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn() }) }));

describe("the root page `/` (v0-40 bug 1)", () => {
  it("has the en landing's title, description and Open Graph tags, from the existing en translations", () => {
    const title = t("en", "landing", "meta.title");
    const description = t("en", "landing", "meta.description");
    const meta = generateMetadata();
    expect(meta.title).toBe(title);
    expect(meta.description).toBe(description);
    expect(meta.openGraph).toMatchObject({ title, description });
    expect(meta.twitter).toMatchObject({ card: "summary_large_image", title, description });
    expect(meta.title).not.toBe("techlatam");
    expect(meta.description).not.toContain("skeleton");
  });

  it("resolves the sharing image against the site origin, not http://localhost:3000 (metadataBase)", () => {
    // Next makes og:image and twitter:image absolute from `metadataBase`; without it they land on localhost.
    expect(String(layoutMetadata.metadataBase)).toBe(new URL(siteOrigin()).href);
  });

  it("draws the card's wordmark as tech in the text colour and latam in accent-text", () => {
    const html = renderToStaticMarkup(<RootRedirectPage />);
    expect(html).toMatch(/<h1[^>]*>tech<span class="text-accent-text">latam<\/span><\/h1>/);
  });

  it("carries the links to /en, /es and /pt in the HTML (inside <noscript>, so JavaScript visitors never see a flash)", () => {
    const html = renderToStaticMarkup(<RootRedirectPage />); // the static export's HTML
    expect(html).toContain("<noscript>");
    expect([...html.matchAll(/href="(\/[a-z]{2})"/g)].map((m) => m[1])).toEqual(["/en", "/es", "/pt"]);
  });

  it("gives /auth/callback and /oauth real titles and keeps them out of search results", () => {
    for (const meta of [callbackMetadata, oauthMetadata]) {
      expect(meta.title).toBeTruthy();
      expect(meta.title).not.toBe("techlatam");
      expect(meta.robots).toEqual({ index: false, follow: false });
    }
  });
});
