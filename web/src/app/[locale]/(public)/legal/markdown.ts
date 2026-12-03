// The smallest Markdown reader that renders web/content/legal/*.md
// faithfully, and nothing more (T040).
//
// Why no dependency: WP01 owns web/package.json and installed no
// Markdown renderer on purpose — research.md's adversarial note flags a
// parser for document input as needing a challenge pass, and WP08's
// instructions say to render with what is available or stop and ask.
// The six legal files use exactly six constructs (`#`/`##`/`###`
// headings, paragraphs, flat `- ` lists, pipe tables, `**strong**`,
// `` `code` `` and `[label](href)`), which is checked by
// markdown.test.ts's syntax inventory — so a general CommonMark engine
// would be ~50 kB of transitive dependency to parse a dialect this
// file covers in a page. If the content ever grows a construct listed
// as unsupported below, that test fails and the trade-off gets revisited.
//
// Deliberately NOT supported, and why that is safe here: raw HTML,
// nested lists, block quotes, fenced code, images, reference links,
// emphasis with `_`. Any of those falls through to literal text rather
// than being interpreted — the conservative direction. In particular
// raw HTML is never emitted: every value below is rendered as a React
// child, which React escapes, so even though web/content/legal/ is our
// own trusted content there is no `dangerouslySetInnerHTML` path at all.

export type Inline =
  | { readonly kind: "text"; readonly value: string }
  | { readonly kind: "strong"; readonly value: string }
  | { readonly kind: "code"; readonly value: string }
  | { readonly kind: "link"; readonly value: string; readonly href: string };

/** One table row: a list of cells, each a list of inline runs. */
export type Row = readonly (readonly Inline[])[];

export type Block =
  | { readonly kind: "heading"; readonly level: 1 | 2 | 3; readonly id: string; readonly text: readonly Inline[] }
  | { readonly kind: "paragraph"; readonly text: readonly Inline[] }
  | { readonly kind: "list"; readonly items: readonly (readonly Inline[])[] }
  | { readonly kind: "table"; readonly head: Row; readonly rows: readonly Row[] };

export interface MarkdownDocument {
  /** The `title:` front-matter value, or "" when absent. */
  readonly title: string;
  readonly blocks: readonly Block[];
}

const FRONT_MATTER = /^---\n([\s\S]*?)\n---\n?/;
// eslint-disable-next-line sonarjs/super-linear-regex -- `#{1,3}` and `.*` are adjacent, not nested, and each line this runs against (one `lines[]` entry) is already bounded; no adversarial input can make this backtrack super-linearly.
const HEADING = /^(#{1,3}) +(.*)$/;
// Lazy quantifiers are avoided on purpose: a negated class cannot
// backtrack into the delimiter, so none of these can go super-linear
// on adversarially shaped input (sonarjs/slow-regex).
// eslint-disable-next-line sonarjs/super-linear-regex -- every alternative's quantified group is a negated character class (`[^*]`, `[^\`]`, `[^\]]`, `[^)]`), which cannot backtrack into its own delimiter; see the comment above.
const INLINE = /\*\*([^*]+)\*\*|`([^`]+)`|\[([^\]]+)\]\(([^)]+)\)/g;
const LIST_ITEM = "- ";

/**
 * Hrefs we are willing to emit. Everything else degrades to its label
 * as plain text. `//host/path` (protocol-relative) is deliberately
 * excluded even though it starts with `/`: a browser resolves it
 * against the current protocol to an arbitrary external host, so
 * treating it as internal would be the unsafe direction for content
 * this WP says to "treat as trusted but render conservatively" —
 * caught by `markdown.test.ts`'s `isSafeHref` table.
 */
export function isSafeHref(href: string): boolean {
  return (
    (href.startsWith("/") && !href.startsWith("//")) ||
    href.startsWith("#") ||
    href.startsWith("mailto:") ||
    href.startsWith("https://")
  );
}

function inlineFromMatch(match: RegExpMatchArray): Inline {
  const [, strong, code, label, href] = match;
  if (strong !== undefined) {
    return { kind: "strong", value: strong };
  }
  if (code !== undefined) {
    return { kind: "code", value: code };
  }
  const text = label ?? "";
  return href !== undefined && isSafeHref(href) ? { kind: "link", value: text, href } : { kind: "text", value: text };
}

export function parseInline(text: string): readonly Inline[] {
  const runs: Inline[] = [];
  let consumed = 0;
  for (const match of text.matchAll(INLINE)) {
    const at = match.index;
    if (at > consumed) {
      runs.push({ kind: "text", value: text.slice(consumed, at) });
    }
    runs.push(inlineFromMatch(match));
    consumed = at + match[0].length;
  }
  if (consumed < text.length) {
    runs.push({ kind: "text", value: text.slice(consumed) });
  }
  return runs;
}

/** A stable, unique anchor id for a heading, so the in-page section nav can link to it. */
export function headingId(text: string, taken: Set<string>): string {
  const base =
    text
      .toLowerCase()
      .normalize("NFD")
      .replace(/[\u0300-\u036f]/g, "")
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "") || "section";
  let id = base;
  let suffix = 2;
  while (taken.has(id)) {
    id = `${base}-${String(suffix)}`;
    suffix += 1;
  }
  taken.add(id);
  return id;
}

function cells(line: string): Row {
  return line
    .split("|")
    .slice(1, -1)
    .map((cell) => parseInline(cell.trim()));
}

/** `| a | b |` rows run until the first line that is not one. The second row is the `|---|` rule. */
function takeTable(lines: readonly string[], from: number): { block: Block; next: number } {
  let to = from;
  // eslint-disable-next-line security/detect-object-injection -- `to` is a numeric index bounds-checked against `lines.length` on the same line, into a local array this function received; never a property-name lookup on external input.
  while (to < lines.length && (lines[to] ?? "").startsWith("|")) {
    to += 1;
  }
  const [headLine, , ...bodyLines] = lines.slice(from, to);
  return {
    block: { kind: "table", head: cells(headLine ?? ""), rows: bodyLines.map(cells) },
    next: to,
  };
}

function takeList(lines: readonly string[], from: number): { block: Block; next: number } {
  let to = from;
  // eslint-disable-next-line security/detect-object-injection -- `to` is a numeric index bounds-checked against `lines.length` on the same line, into a local array this function received; never a property-name lookup on external input.
  while (to < lines.length && (lines[to] ?? "").startsWith(LIST_ITEM)) {
    to += 1;
  }
  const items = lines.slice(from, to).map((line) => parseInline(line.slice(LIST_ITEM.length)));
  return { block: { kind: "list", items }, next: to };
}

function startsBlock(line: string): boolean {
  return line.trim() === "" || line.startsWith("|") || line.startsWith(LIST_ITEM) || HEADING.test(line);
}

function takeParagraph(lines: readonly string[], from: number): { block: Block; next: number } {
  let to = from + 1;
  // eslint-disable-next-line security/detect-object-injection -- `to` is a numeric index bounds-checked against `lines.length` on the same line, into a local array this function received; never a property-name lookup on external input.
  while (to < lines.length && !startsBlock(lines[to] ?? "")) {
    to += 1;
  }
  return { block: { kind: "paragraph", text: parseInline(lines.slice(from, to).join(" ")) }, next: to };
}

function takeHeading(line: string, taken: Set<string>): Block {
  const [, hashes, text] = HEADING.exec(line) ?? [];
  const raw = text ?? "";
  return {
    kind: "heading",
    level: (hashes ?? "#").length as 1 | 2 | 3,
    id: headingId(raw, taken),
    text: parseInline(raw),
  };
}

function takeBlock(lines: readonly string[], at: number): { block: Block; next: number } {
  // eslint-disable-next-line security/detect-object-injection -- `at` is the numeric index `parseBlocks`'s own bounds-checked loop passes in, into a local array; never a property-name lookup on external input.
  const line = lines[at] ?? "";
  if (line.startsWith("|")) {
    return takeTable(lines, at);
  }
  if (line.startsWith(LIST_ITEM)) {
    return takeList(lines, at);
  }
  return takeParagraph(lines, at);
}

function parseBlocks(body: string): readonly Block[] {
  const lines = body.split("\n");
  const blocks: Block[] = [];
  const taken = new Set<string>();
  let at = 0;
  while (at < lines.length) {
    // eslint-disable-next-line security/detect-object-injection -- `at` is a numeric index bounds-checked against `lines.length` on the line above, into a local array; never a property-name lookup on external input.
    const line = lines[at] ?? "";
    if (line.trim() === "") {
      at += 1;
    } else if (HEADING.test(line)) {
      blocks.push(takeHeading(line, taken));
      at += 1;
    } else {
      const step = takeBlock(lines, at);
      blocks.push(step.block);
      at = step.next;
    }
  }
  return blocks;
}

/** Reads only `title:`; `updated:` is rendered from the document body's own "Last updated" line. */
function frontMatterTitle(block: string): string {
  for (const line of block.split("\n")) {
    const [key, ...rest] = line.split(":");
    if (key?.trim() === "title") {
      return rest.join(":").trim().replace(/^"|"$/g, "");
    }
  }
  return "";
}

export function parseMarkdownDocument(source: string): MarkdownDocument {
  const matter = FRONT_MATTER.exec(source);
  return {
    title: frontMatterTitle(matter?.[1] ?? ""),
    blocks: parseBlocks(source.slice(matter?.[0].length ?? 0)),
  };
}
