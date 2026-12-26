import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { assertSupportedLocale, localePath } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { CARD_CLASS, CARD_HEADING_CLASS, PageMain, PageTitleBlock } from "../content-page";
import {
  PHONE_BODY_CELL_CLASS,
  PHONE_ROW_CLASS,
  PHONE_TABLE_CLASS,
  PHONE_TBODY_CLASS,
  PHONE_THEAD_CLASS,
  PHONE_TITLE_CELL_CLASS,
} from "../phone-cards";
import type { SourceCredit, SourceKind } from "./sources-data";
import { JOB_SOURCES } from "./sources-data";

/**
 * The Sources page (T039, FR-011), from
 * docs/design/pages/Sources.dc.html.
 *
 * Content is PRD §8 and only PRD §8: §8.1's allowed sources (in
 * `sources-data.ts`, as data), §8.2's rules for every job, and a
 * statement of what is not used that covers both §8.4's not-yet-confirmed
 * sources and §8.5's excluded list without naming either as something we read.
 *
 * Departures from the design file: no board logos (ARCHITECTURE §12 /
 * §8.3 — Remote OK forbids its logo), no outbound links to the boards
 * (both explained in `sources-data.ts`), and no "Coverage" column
 * ("[N] companies" / "[N] jobs"): there is no public per-source count
 * to show (a backend gap, reported in the WP06 handover).
 */
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "content", "sources.title"),
    description: t(locale, "content", "sources.description"),
    pathSuffix: "/sources",
  });
}

const KIND_LABEL_KEYS = { ats: "sources.kinds.ats.label", board: "sources.kinds.board.label" } as const;

// A dynamic template-literal key cannot satisfy the typed dictionary's
// literal key union (the established pattern — see
// components/public/landing-how-it-works.tsx's STEPS), so the keys are
// spelled out.
const CREDIT_KEYS = {
  ats: "sources.kinds.ats.credit",
  getonbrd: "sources.credits.getonbrd",
  himalayas: "sources.credits.himalayas",
  remoteok: "sources.credits.remoteok",
  jobicy: "sources.credits.jobicy",
} as const;

function kindLabelKey(kind: SourceKind): (typeof KIND_LABEL_KEYS)[SourceKind] {
  // eslint-disable-next-line security/detect-object-injection -- kind: SourceKind is a closed two-member union, never external input.
  return KIND_LABEL_KEYS[kind];
}

function creditKey(credit: SourceCredit): (typeof CREDIT_KEYS)[SourceCredit] {
  // eslint-disable-next-line security/detect-object-injection -- credit: SourceCredit is a closed union, never external input.
  return CREDIT_KEYS[credit];
}

// The cell box of the table from 641 px up; the phone card's own classes are in `../phone-cards.ts`.
const CELL_CLASS = "min-[641px]:border-b min-[641px]:border-border min-[641px]:p-3";
// The design's table card (`CARD_CLASS`: 18 px radius, 1 px line, padding 24; keep in step with `CARD_BASE` in
// `../content-page.tsx`) and its scroller, from 641 px up only: on
// a phone each row is its own card, so the table has no box around it (as on the legal pages) and nothing scrolls.
const TABLE_CARD_CLASS =
  "min-[641px]:box-border min-[641px]:flex min-[641px]:flex-col min-[641px]:rounded-[18px] min-[641px]:border min-[641px]:border-border min-[641px]:bg-surface min-[641px]:p-6";

/**
 * A board's followed link back (Remote OK's API terms ask for one without nofollow; Himalayas and Jobicy ask for a
 * link too): a plain anchor inline after the credit, in the design's default link style, with no rel at all.
 */
function BoardLink({ href }: { readonly href: string }): React.ReactElement {
  return (
    <>
      {" · "}
      <a href={href} className="text-accent-text underline">
        {new URL(href).host}
      </a>
    </>
  );
}

/**
 * The table card (Sources.dc.html): from 641 px the card scrolls its table sideways if it must; at 640 px and below each
 * source is a stacked, labelled card and nothing scrolls, so the page never does (v1-75, Sources.md "Phone cards").
 */
function SourcesTable({ locale }: { readonly locale: Locale }): React.ReactElement {
  const labels = {
    type: t(locale, "content", "sources.table.type"),
    credit: t(locale, "content", "sources.table.credit"),
  };
  return (
    <div className={TABLE_CARD_CLASS}>
      <div className="min-[641px]:overflow-x-auto">
        <table role="table" className={`w-full border-collapse ${PHONE_TABLE_CLASS} min-[641px]:min-w-[560px]`}>
          <caption className="sr-only">{t(locale, "content", "sources.table.caption")}</caption>
          <thead role="rowgroup" className={PHONE_THEAD_CLASS}>
            <tr role="row" className="text-left text-[13px] text-muted">
              {(["source", "type", "credit"] as const).map((column) => (
                <th key={column} role="columnheader" scope="col" className="border-b border-border px-3 py-2.5">
                  {t(locale, "content", `sources.table.${column}`)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody role="rowgroup" className={PHONE_TBODY_CLASS}>
            {JOB_SOURCES.map((source) => (
              <tr key={source.name} role="row" className={PHONE_ROW_CLASS}>
                <th
                  scope="row"
                  role="rowheader"
                  className={`${CELL_CLASS} text-left font-semibold ${PHONE_TITLE_CELL_CLASS}`}
                >
                  {source.name}
                </th>
                <td role="cell" data-label={labels.type} className={`${CELL_CLASS} ${PHONE_BODY_CELL_CLASS}`}>
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-chip px-2.5 py-1 text-[12px] font-medium whitespace-nowrap text-muted">
                    {t(locale, "content", kindLabelKey(source.kind))}
                  </span>
                </td>
                <td
                  role="cell"
                  data-label={labels.credit}
                  className={`${CELL_CLASS} min-[641px]:text-[14px] ${PHONE_BODY_CELL_CLASS}`}
                >
                  {t(locale, "content", creditKey(source.credit))}
                  {source.link === undefined ? null : <BoardLink href={source.link} />}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

/** A stand-alone text link (the design's default anchor: accent-text, underlined), 44 px high. */
const INLINE_LINK_CLASS = "inline-flex min-h-11 items-center self-start text-[14px] text-accent-text underline";

const NOTE_CARD_CLASS = `${CARD_CLASS} flex-[1_1_260px] gap-2`;
const NOTE_BODY_CLASS = "m-0 text-[14px] leading-[1.6] text-muted";

export default async function SourcesPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return (
    <PageMain>
      <PageTitleBlock heading={t(locale, "content", "sources.heading")} intro={t(locale, "content", "sources.intro")} />
      <SourcesTable locale={locale} />
      <a href={`${localePath(locale)}/coverage`} className={INLINE_LINK_CLASS}>
        {t(locale, "coverage", "links.fromSources")}
      </a>
      <div className="flex flex-wrap gap-4">
        <section className={NOTE_CARD_CLASS}>
          <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "sources.refresh.heading")}</h2>
          <p className={NOTE_BODY_CLASS}>{t(locale, "content", "sources.refresh.body")}</p>
        </section>
        <section className={NOTE_CARD_CLASS}>
          <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "sources.notUsed.heading")}</h2>
          <p className={NOTE_BODY_CLASS}>{t(locale, "content", "sources.notUsed.body")}</p>
        </section>
        <section className={NOTE_CARD_CLASS}>
          <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "sources.removal.heading")}</h2>
          <p className={NOTE_BODY_CLASS}>{t(locale, "content", "sources.removal.body")}</p>
          {/*
           * The removal contact: PRD F9 requires one of this page and the footer to carry it, and both do — the
           * footer's "Remove my company" link and this button are the same address (web/content/legal/terms.*.md §1
           * and §12). Sources.dc.html draws it as a secondary button 40 px tall; it is built at 44 (maintainer
           * 2026-12-04: buttons are at least 44 px).
           */}
          <div>
            <a
              href="mailto:hola@techlatam.dev"
              className="box-border inline-flex min-h-11 items-center justify-center gap-2 rounded-[8px] border border-border bg-surface px-3.5 py-[9px] text-[14px] font-semibold whitespace-nowrap text-text"
            >
              {t(locale, "content", "sources.removal.cta")}
            </a>
          </div>
        </section>
      </div>
    </PageMain>
  );
}
