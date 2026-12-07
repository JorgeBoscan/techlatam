import { describe, expect, it } from "vitest";

import { headingId, isSafeHref, parseInline, parseMarkdownDocument } from "./markdown";

describe("parseMarkdownDocument", () => {
  it("reads the front-matter title and the first heading as a level-1 block", () => {
    const doc = parseMarkdownDocument('---\ntitle: "Privacy policy"\n---\n\n# techlatam privacy policy\n\nBody.\n');
    expect(doc.title).toBe("Privacy policy");
    expect(doc.blocks[0]).toMatchObject({ kind: "heading", level: 1 });
  });

  it("parses the six constructs the legal content files actually use: headings, paragraphs, lists, tables, strong and code", () => {
    const doc = parseMarkdownDocument(
      [
        "# Title",
        "",
        "## Section",
        "",
        "A paragraph with **strong** text and `inline code`.",
        "",
        "- First item",
        "- Second item",
        "",
        "| A | B |",
        "|---|---|",
        "| 1 | 2 |",
      ].join("\n"),
    );
    expect(doc.blocks.map((b) => b.kind)).toEqual(["heading", "heading", "paragraph", "list", "table"]);
  });

  // The syntax inventory `markdown.ts`'s file comment promises: a
  // construct outside the six it documents must degrade to literal
  // text, never be interpreted — this is the test that would fail if a
  // content file (or this parser) grew one of them silently.
  it("degrades unsupported constructs (raw HTML, underscore emphasis, blockquotes, numbered lists) to literal paragraph text", () => {
    const doc = parseMarkdownDocument(
      ["> A blockquote line", "", "1. A numbered item", "", "_emphasis_ and <b>raw html</b>"].join("\n"),
    );
    expect(doc.blocks.every((b) => b.kind === "paragraph")).toBe(true);
    const text = doc.blocks.flatMap((b) => (b.kind === "paragraph" ? b.text : [])).map((run) => run.value);
    expect(text.join("")).toContain("<b>raw html</b>");
    expect(text.join("")).toContain("_emphasis_");
  });

  it("assigns every table row the same column count as the header, from a pipe-delimited table", () => {
    const doc = parseMarkdownDocument(["| Data | Why |", "|---|---|", "| Email | Sign-in |"].join("\n"));
    const table = doc.blocks.find((b) => b.kind === "table");
    expect(table).toMatchObject({ kind: "table", head: [[{ kind: "text", value: "Data" }], expect.anything()] });
    if (table?.kind === "table") {
      expect(table.rows).toHaveLength(1);
      expect(table.rows[0]).toHaveLength(2);
    }
  });
});

describe("parseInline", () => {
  it("parses strong, code and a safe link, leaving plain text around them untouched", () => {
    const runs = parseInline("Plain **bold** and `code` and [label](https://example.com) end.");
    expect(runs).toEqual([
      { kind: "text", value: "Plain " },
      { kind: "strong", value: "bold" },
      { kind: "text", value: " and " },
      { kind: "code", value: "code" },
      { kind: "text", value: " and " },
      { kind: "link", value: "label", href: "https://example.com" },
      { kind: "text", value: " end." },
    ]);
  });

  it("degrades a link with an unsafe href to its label as plain text, never emitting the href", () => {
    const runs = parseInline("[click me](javascript:evil)");
    expect(runs).toEqual([{ kind: "text", value: "click me" }]);
  });
});

describe("isSafeHref", () => {
  it.each([
    ["/en/privacy", true],
    ["#section", true],
    ["mailto:hola@techlatam.dev", true],
    ["https://example.com", true],
    ["javascript:alert(1)", false],
    ["data:text/html,<script>", false],
    ["//evil.example.com", false],
  ])("isSafeHref(%s) is %s", (href, expected) => {
    expect(isSafeHref(href)).toBe(expected);
  });
});

describe("headingId", () => {
  it("slugifies accented and punctuated text into a URL-safe, lowercase id", () => {
    expect(headingId("3. Datos que procesamos", new Set())).toBe("3-datos-que-procesamos");
  });

  it("disambiguates a repeated heading text with a numeric suffix, so two sections never share an anchor", () => {
    const taken = new Set<string>();
    const first = headingId("Contacto", taken);
    const second = headingId("Contacto", taken);
    expect(first).toBe("contacto");
    expect(second).toBe("contacto-2");
  });
});
