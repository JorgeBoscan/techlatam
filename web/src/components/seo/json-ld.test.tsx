import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { JsonLd, serializeJsonLd } from "./json-ld";
import type { JsonLdObject } from "./structured-data";

describe("serializeJsonLd", () => {
  it("escapes every '<' so a literal '</script>' in a value can't terminate the element", () => {
    const data: JsonLdObject = {
      "@context": "https://schema.org",
      "@type": "Organization",
      name: "</script><script>alert(1)",
    };
    const serialized = serializeJsonLd(data);
    expect(serialized).not.toContain("</script>");
    expect(serialized).toContain("\\u003c/script>\\u003cscript>alert(1)");
  });

  it("round-trips back to the original object once un-escaped (valid JSON, not just present)", () => {
    const data: JsonLdObject = {
      "@context": "https://schema.org",
      "@type": "WebSite",
      name: "techlatam",
      url: "https://techlatam.dev/en",
    };
    const parsed = JSON.parse(serializeJsonLd(data).replace(/\\u003c/g, "<")) as JsonLdObject;
    expect(parsed).toEqual(data);
  });
});

describe("JsonLd", () => {
  it('renders a <script type="application/ld+json"> with no dangerouslySetInnerHTML, containing the serialized data as literal text', () => {
    const data: JsonLdObject = {
      "@context": "https://schema.org",
      "@type": "Organization",
      name: "techlatam",
      url: "https://techlatam.dev",
    };
    const html = renderToStaticMarkup(<JsonLd data={data} />);
    expect(html).toBe(`<script type="application/ld+json">${serializeJsonLd(data)}</script>`);
  });

  it("a value containing '</script>' never produces a closing tag earlier than the real one in the rendered HTML", () => {
    const data: JsonLdObject = {
      "@context": "https://schema.org",
      "@type": "Organization",
      name: "</script><img onerror=alert(1)>",
    };
    const html = renderToStaticMarkup(<JsonLd data={data} />);
    const firstClose = html.indexOf("</script>");
    expect(firstClose).toBe(html.length - "</script>".length);
  });
});
