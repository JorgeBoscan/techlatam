import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Fragment } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localeNativeName, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";

import { PageMain, pageTitleClass } from "../content-page";
import type { Block, Inline, MarkdownDocument, Row } from "./markdown";
import { parseMarkdownDocument } from "./markdown";

/**
 * Privacy policy and terms (T040, FR-012), rendered from
 * `web/content/legal/{privacy,terms}.{en,es,pt}.md` at build time.
 *
 * The content files are the single source of truth: no legal sentence
 * exists in a component or a locale file, because two copies of a
 * privacy policy is a compliance problem rather than a style one. The
 * only translated strings this page uses are chrome — the document
 * switcher's labels (reused from the `nav` namespace, which the footer
 * already links with) and the section nav's label.
 *
 * Layout follows docs/design/pages/Legal.dc.html: a pill row of the four
 * legal destinations, a section index built from the document's own
 * level-2 headings beside a text column of at most 760 px (the index stacks
 * above the text on a phone), and the document grouped into sections.
 * The design draws the pills as a `role="tablist"`; here they are plain
 * links (Privacy and Terms are separate pages, not panels; "Remove my
 * company" and "Support" have no page of their own, so they are the same
 * mailto links the footer has), which works with JavaScript disabled
 * (NFR-010).
 */
export type LegalKind = "privacy" | "terms";

/** Read at build time from web/content/legal/. `process.cwd()` is `web/` for both `next build` and Vitest. */
export function loadLegalDocument(kind: LegalKind, locale: Locale): MarkdownDocument {
  const file = join(process.cwd(), "content", "legal", `${kind}.${locale}.md`);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- both parts come from closed literal unions (LegalKind, Locale), never from a request or user input; a missing translation must throw loudly at build time (a silent English fallback on a privacy policy is a compliance gap).
  return parseMarkdownDocument(readFileSync(file, "utf8"));
}

function plainText(runs: readonly Inline[]): string {
  return runs.map((run) => run.value).join("");
}

function InlineRuns({ runs }: { readonly runs: readonly Inline[] }): React.ReactElement {
  return (
    <>
      {runs.map((run, index) => (
        <InlineRun key={index} run={run} />
      ))}
    </>
  );
}

function InlineRun({ run }: { readonly run: Inline }): React.ReactElement {
  switch (run.kind) {
    case "strong":
      return <strong className="font-semibold text-text">{run.value}</strong>;
    case "code":
      return <code className="rounded-[4px] bg-chip px-1 py-0.5 text-[0.9em]">{run.value}</code>;
    case "link":
      return (
        <a href={run.href} className="text-accent-text underline">
          {run.value}
        </a>
      );
    case "text":
      return <>{run.value}</>;
  }
}

const HEADING_CLASS = {
  // scroll-mt-[84px]: the design's `[id]{scroll-margin-top:84px}`, so an in-page anchor does not land under the sticky
  // header (T040: "anchors must survive the sticky header").
  1: pageTitleClass(36),
  2: "m-0 scroll-mt-[84px] font-display text-[20px] leading-[1.2] font-bold tracking-[-0.01em] text-text",
  3: "m-0 mt-2 scroll-mt-[84px] text-[17px] font-semibold text-text",
} as const;

function HeadingBlock({ block }: { readonly block: HeadingBlockType }): React.ReactElement {
  // Real h1/h2/h3 in document order, so a screen reader can navigate
  // the document: the level comes from the Markdown, never from how
  // large the heading should look.
  const className = HEADING_CLASS[block.level];
  const children = <InlineRuns runs={block.text} />;
  if (block.level === 1) {
    return (
      <h1 id={block.id} className={className}>
        {children}
      </h1>
    );
  }
  if (block.level === 2) {
    return (
      <h2 id={block.id} className={className}>
        {children}
      </h2>
    );
  }
  return (
    <h3 id={block.id} className={className}>
      {children}
    </h3>
  );
}

// v1-73: at 640 px and below a table is a list of cards (the Applications phone card: 1 px line, radius 12, surface,
// padding 12/14, 8 px between cards; first cell 15 px ink title, the rest 13 px muted under a 12 px label). Today's
// table classes are the `min-[641px]:` ones. `display` changes drop the implicit table roles in some browsers, so
// every element carries its role explicitly. The label is CSS alt text (`attr(data-label) / ""`), so it is drawn but
// not read a second time after the column header names the cell.
const CELL_CLASS = "min-[641px]:border-b min-[641px]:border-border min-[641px]:px-3 min-[641px]:py-2.5";
const HEAD_CELL_CLASS = `${CELL_CLASS} text-left font-semibold text-text`;
const BODY_CELL_CLASS = `${CELL_CLASS} align-top max-[640px]:block max-[640px]:min-w-0 max-[640px]:text-[13px] max-[640px]:break-words max-[640px]:before:block max-[640px]:before:text-[12px] max-[640px]:before:font-medium max-[640px]:before:text-muted max-[640px]:before:content-[attr(data-label)_/_""]`;
const TITLE_CELL_CLASS = `${CELL_CLASS} align-top max-[640px]:block max-[640px]:min-w-0 max-[640px]:text-[15px] max-[640px]:font-semibold max-[640px]:break-words max-[640px]:text-text`;
const CARD_CLASS =
  "max-[640px]:flex max-[640px]:flex-col max-[640px]:gap-1 max-[640px]:rounded-[12px] max-[640px]:border max-[640px]:border-border max-[640px]:bg-surface max-[640px]:px-[14px] max-[640px]:py-3";

function TableCells({
  row,
  labels,
}: {
  readonly row: Row;
  /** The head row's text per column, for the body rows' `data-label`; none for the head row itself. */
  readonly labels?: readonly string[];
}): React.ReactElement {
  if (labels === undefined) {
    return (
      <tr role="row">
        {row.map((cell, index) => (
          <th key={index} role="columnheader" scope="col" className={HEAD_CELL_CLASS}>
            <InlineRuns runs={cell} />
          </th>
        ))}
      </tr>
    );
  }
  return (
    <tr role="row" className={CARD_CLASS}>
      {row.map((cell, index) => (
        <td
          key={index}
          role="cell"
          // eslint-disable-next-line security/detect-object-injection -- index of a numeric map over the row's cells.
          data-label={labels[index]}
          className={index === 0 ? TITLE_CELL_CLASS : BODY_CELL_CLASS}
        >
          <InlineRuns runs={cell} />
        </td>
      ))}
    </tr>
  );
}

function BlockView({
  block,
  small = false,
  trailing,
}: {
  readonly block: Block;
  readonly small?: boolean;
  readonly trailing?: React.ReactNode;
}): React.ReactElement {
  switch (block.kind) {
    case "heading":
      return <HeadingBlock block={block} />;
    case "paragraph":
      return (
        <p className={`m-0 leading-[1.6] text-muted ${small ? "text-[13px]" : "text-[15px]"}`}>
          <InlineRuns runs={block.text} />
          {trailing}
        </p>
      );
    case "list":
      return (
        <ul className="m-0 flex list-disc flex-col gap-2 pl-5 text-[15px] leading-[1.6] text-muted">
          {block.items.map((item, index) => (
            <li key={index}>
              <InlineRuns runs={item} />
            </li>
          ))}
        </ul>
      );
    case "table": {
      // Tables never widen the page (web/AGENTS.md: no horizontal page scroll at 360 px). From 641 px they scroll
      // inside their own box as before; at 640 px and below each row is a card and nothing scrolls.
      const labels = block.head.map(plainText);
      return (
        <div className="min-[641px]:overflow-x-auto min-[641px]:rounded-[12px] min-[641px]:border min-[641px]:border-border min-[641px]:bg-surface">
          <table
            role="table"
            className="w-full border-collapse text-[14px] text-muted max-[640px]:block min-[641px]:min-w-[520px]"
          >
            <thead role="rowgroup" className="max-[640px]:sr-only">
              <TableCells row={block.head} />
            </thead>
            <tbody role="rowgroup" className="max-[640px]:flex max-[640px]:flex-col max-[640px]:gap-2">
              {block.rows.map((row, index) => (
                <TableCells key={index} row={row} labels={labels} />
              ))}
            </tbody>
          </table>
        </div>
      );
    }
  }
}

type HeadingBlockType = Extract<Block, { kind: "heading" }>;

const CONTACT_EMAIL = "hola@techlatam.dev";
const GITHUB_ISSUES_URL = "https://github.com/JorgeBoscan/techlatam/issues";

// Legal.dc.html `role=tablist` pills: radius 999, padding 8/14, 16 px (`font: inherit`), min height 40 (built at 44:
// buttons are at least 44 px, maintainer 2026-12-04). Active = `ink` fill with `bg` text.
const TAB_CLASS =
  "box-border inline-flex min-h-11 items-center rounded-full border px-3.5 py-2 text-[16px] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";
const TAB_ACTIVE = `${TAB_CLASS} border-text bg-text text-bg`;
const TAB_IDLE = `${TAB_CLASS} border-border bg-surface text-text`;

function LegalTabs({ locale, kind }: { readonly locale: Locale; readonly kind: LegalKind }) {
  const root = localePath(locale);
  const links = [
    { href: `${root}/privacy`, label: t(locale, "content", "legal.tabs.privacy"), current: kind === "privacy" },
    { href: `${root}/terms`, label: t(locale, "content", "legal.tabs.terms"), current: kind === "terms" },
    { href: `mailto:${CONTACT_EMAIL}`, label: t(locale, "content", "legal.tabs.removal"), current: false },
    { href: `mailto:${CONTACT_EMAIL}`, label: t(locale, "content", "legal.tabs.support"), current: false },
    // The code is public (v0-40): bug reports can go to GitHub Issues as well as the email above (PRD F9).
    { href: GITHUB_ISSUES_URL, label: t(locale, "content", "legal.tabs.issues"), current: false },
  ];
  return (
    <nav aria-label={t(locale, "content", "legal.documentsLabel")} className="flex flex-wrap gap-2">
      {links.map((link) => (
        <a
          key={link.label}
          href={link.href}
          aria-current={link.current ? "page" : undefined}
          className={link.current ? TAB_ACTIVE : TAB_IDLE}
        >
          {link.label}
        </a>
      ))}
    </nav>
  );
}

// Legal.dc.html: "Last updated: [date] · English | Español | Português", the three languages of this same document as
// plain links in the page's default link style (accent text, underlined), the current one marked.
function LanguageLinks({ locale, kind }: { readonly locale: Locale; readonly kind: LegalKind }): React.ReactElement {
  return (
    <>
      {" · "}
      {SUPPORTED_LOCALES.map((code, index) => (
        <Fragment key={code}>
          {index > 0 && " | "}
          <a
            href={`${localePath(code)}/${kind}`}
            hrefLang={code}
            aria-current={code === locale ? "page" : undefined}
            className="text-accent-text underline"
          >
            {localeNativeName(code)}
          </a>
        </Fragment>
      ))}
    </>
  );
}

function isSection(block: Block): block is HeadingBlockType {
  return block.kind === "heading" && block.level === 2;
}

// Legal.dc.html `nav aria-label="Sections"`: `flex: 1 1 200px; max-width: 240px`, links `display:block`, 14 px `muted`,
// padding 6/10, drawn about 29 px tall and edge to edge (a two-line label is taller). The link is its own drawn box and
// nothing more: the links touch, so no tap area can grow past the drawn box without covering a neighbour's drawn area
// (taps on a link's bottom rows would open the next section). That 29 px box is "as large as fits" (standing rule
// 2026-12-04, Legal.md A3). `leading-[normal]` is the design's line height (the source sets none).
function SectionNav({ locale, doc }: { readonly locale: Locale; readonly doc: MarkdownDocument }) {
  const sections = doc.blocks.filter(isSection);
  return (
    <nav
      aria-label={t(locale, "content", "legal.sectionsLabel")}
      className="flex max-w-[240px] flex-[1_1_200px] flex-col"
    >
      {sections.map((section) => (
        <a
          key={section.id}
          href={`#${section.id}`}
          className="block px-2.5 py-1.5 text-[14px] leading-[normal] text-muted"
        >
          {plainText(section.text)}
        </a>
      ))}
    </nav>
  );
}

interface Section {
  readonly heading: HeadingBlockType;
  readonly blocks: Block[];
}

/** The blocks before the first level-2 heading, then one group per level-2 heading with everything up to the next. */
function groupBlocks(blocks: readonly Block[]): { lead: Block[]; sections: Section[] } {
  const lead: Block[] = [];
  const sections: Section[] = [];
  for (const block of blocks) {
    const current = sections[sections.length - 1];
    if (block.kind === "heading" && block.level === 1) {
      // The page's h1 is the document title (Legal.dc.html: "Privacy policy"), drawn above; the file's own `# ...`
      // heading ("techlatam privacy policy") is not repeated.
      continue;
    }
    if (isSection(block)) {
      sections.push({ heading: block, blocks: [] });
    } else if (current === undefined) {
      lead.push(block);
    } else {
      current.blocks.push(block);
    }
  }
  return { lead, sections };
}

export function LegalPage({
  locale,
  kind,
  doc,
}: {
  readonly locale: Locale;
  readonly kind: LegalKind;
  readonly doc: MarkdownDocument;
}): React.ReactElement {
  const { lead, sections } = groupBlocks(doc.blocks);
  return (
    <PageMain gap="gap-5">
      <LegalTabs locale={locale} kind={kind} />
      <div className="flex flex-wrap items-start gap-8">
        <SectionNav locale={locale} doc={doc} />
        <article className="flex max-w-[760px] min-w-0 flex-[999_1_560px] flex-col gap-5">
          <h1 className={HEADING_CLASS[1]}>{doc.title}</h1>
          {lead.map((block, index) => (
            // The line under the title ("Last updated: ...") is drawn small.
            <BlockView
              key={index}
              block={block}
              small={index === 0}
              trailing={index === 0 ? <LanguageLinks locale={locale} kind={kind} /> : undefined}
            />
          ))}
          {sections.map((section) => (
            <section key={section.heading.id} className="flex flex-col gap-2">
              <HeadingBlock block={section.heading} />
              {section.blocks.map((block, index) => (
                <BlockView key={index} block={block} />
              ))}
            </section>
          ))}
        </article>
      </div>
    </PageMain>
  );
}
