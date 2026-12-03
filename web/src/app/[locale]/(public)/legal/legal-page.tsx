import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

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
 * Layout follows docs/design/pages/Legal.dc.html: a document switcher,
 * a sticky in-page section nav built from the document's own level-2
 * headings, and a readable measure for the prose. The design draws the
 * switcher as a `role="tablist"`; here they are plain links to the two
 * real routes, which is both more honest (they are separate pages, not
 * panels) and the only version that works with JavaScript disabled
 * (NFR-010).
 */
export type LegalKind = "privacy" | "terms";

/** Read at build time from web/content/legal/. `process.cwd()` is `web/` for both `next build` and Vitest. */
export function loadLegalDocument(kind: LegalKind, locale: Locale): MarkdownDocument {
  const file = join(process.cwd(), "content", "legal", `${kind}.${locale}.md`);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- both parts come from closed literal unions (LegalKind, Locale), never from a request or user input; a missing translation must throw loudly at build time (a silent English fallback on a privacy policy is a compliance gap).
  return parseMarkdownDocument(readFileSync(file, "utf8"));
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
  // scroll-mt clears the sticky header so an in-page anchor does not
  // land under it (T040: "anchors must survive the sticky header").
  1: "scroll-mt-24 font-display text-[clamp(28px,5vw,38px)] leading-[1.15] font-bold tracking-tight text-text",
  2: "scroll-mt-24 mt-10 font-display text-[22px] font-bold text-text",
  3: "scroll-mt-24 mt-6 text-[17px] font-semibold text-text",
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

function TableCells({ row, head }: { readonly row: Row; readonly head: boolean }): React.ReactElement {
  const className = head
    ? "border-b border-border px-3 py-2.5 text-left font-semibold text-text"
    : "border-b border-border px-3 py-2.5 align-top";
  return (
    <tr>
      {row.map((cell, index) =>
        head ? (
          <th key={index} scope="col" className={className}>
            <InlineRuns runs={cell} />
          </th>
        ) : (
          <td key={index} className={className}>
            <InlineRuns runs={cell} />
          </td>
        ),
      )}
    </tr>
  );
}

function BlockView({ block }: { readonly block: Block }): React.ReactElement {
  switch (block.kind) {
    case "heading":
      return <HeadingBlock block={block} />;
    case "paragraph":
      return (
        <p className="mt-4 text-[15px] leading-relaxed text-muted">
          <InlineRuns runs={block.text} />
        </p>
      );
    case "list":
      return (
        <ul className="mt-4 flex list-disc flex-col gap-2 pl-5 text-[15px] leading-relaxed text-muted">
          {block.items.map((item, index) => (
            <li key={index}>
              <InlineRuns runs={item} />
            </li>
          ))}
        </ul>
      );
    case "table":
      // Tables scroll inside their own box rather than widening the
      // page: web/AGENTS.md forbids horizontal page scroll at 360 px.
      return (
        <div className="mt-5 overflow-x-auto rounded-[14px] border border-border bg-surface">
          <table className="w-full min-w-[520px] border-collapse text-sm text-muted">
            <thead>
              <TableCells row={block.head} head />
            </thead>
            <tbody>
              {block.rows.map((row, index) => (
                <TableCells key={index} row={row} head={false} />
              ))}
            </tbody>
          </table>
        </div>
      );
  }
}

function DocumentSwitcher({ locale, kind }: { readonly locale: Locale; readonly kind: LegalKind }) {
  const root = localePath(locale);
  const links = [
    { href: `${root}/privacy`, label: t(locale, "nav", "footer.privacy"), current: kind === "privacy" },
    { href: `${root}/terms`, label: t(locale, "nav", "footer.terms"), current: kind === "terms" },
  ];
  return (
    <nav aria-label={t(locale, "content", "legal.documentsLabel")} className="flex flex-wrap gap-2">
      {links.map((link) => (
        <a
          key={link.href}
          href={link.href}
          aria-current={link.current ? "page" : undefined}
          // inline-flex min-h-11 items-center: WP23's tail sweep
          // measured these pills at ~36px tall (below NFR-003's 44px
          // floor) — px-4 py-2 alone wasn't enough.
          className={
            link.current
              ? "inline-flex min-h-11 items-center rounded-full bg-accent-soft px-4 py-2 text-sm font-semibold text-accent-text"
              : "inline-flex min-h-11 items-center rounded-full border border-border px-4 py-2 text-sm font-semibold text-muted hover:text-text"
          }
        >
          {link.label}
        </a>
      ))}
    </nav>
  );
}

type HeadingBlockType = Extract<Block, { kind: "heading" }>;

function isSection(block: Block): block is HeadingBlockType {
  return block.kind === "heading" && block.level === 2;
}

function plainText(runs: readonly Inline[]): string {
  return runs.map((run) => run.value).join("");
}

function SectionNav({ locale, doc }: { readonly locale: Locale; readonly doc: MarkdownDocument }) {
  const sections = doc.blocks.filter(isSection);
  return (
    <nav
      aria-label={t(locale, "content", "legal.sectionsLabel")}
      className="flex h-max flex-col gap-1.5 text-sm text-muted min-[900px]:sticky min-[900px]:top-24"
    >
      {sections.map((section) => (
        // inline-flex min-h-11 items-center: WP23's tail sweep measured
        // each of these 12 section links at ~20px tall (below NFR-003's
        // 44px floor).
        <a
          key={section.id}
          href={`#${section.id}`}
          className="inline-flex min-h-11 items-center hover:text-text hover:underline"
        >
          {plainText(section.text)}
        </a>
      ))}
    </nav>
  );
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
  return (
    <>
      <Breadcrumbs
        locale={locale}
        trail={[{ label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) }, { label: doc.title }]}
      />
      <div className="mx-auto flex max-w-[1200px] flex-col gap-7 px-5 pb-14 sm:px-6 min-[820px]:pb-[88px]">
        <DocumentSwitcher locale={locale} kind={kind} />
        {/* grid-cols-1: WP23's tail sweep measured a 542px-wide
            SectionNav overflowing the page below 900px (NFR-002) — an
            unconstrained single-column grid sizes its implicit column
            to its content's max-content width ("auto" track sizing)
            rather than the container's width, so the section nav's
            longest unwrapped line pushed the whole page wide. An
            explicit `grid-cols-1` (`minmax(0, 1fr)`, not `auto`) caps
            it at the container's width below 900px; `min-[900px]:` then
            overrides it back to the two-column layout as before. */}
        <div className="grid grid-cols-1 gap-9 min-[900px]:grid-cols-[220px_1fr]">
          <SectionNav locale={locale} doc={doc} />
          <article className="max-w-[72ch]">
            {doc.blocks.map((block, index) => (
              <BlockView key={index} block={block} />
            ))}
          </article>
        </div>
      </div>
    </>
  );
}
