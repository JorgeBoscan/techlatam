import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { assertSupportedLocale } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { CARD_CLASS, ContentPageHeader } from "../content-page";
import type { SourceKind } from "./sources-data";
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
 * Two deliberate departures from the design file, both explained in
 * `sources-data.ts`: no board logos (ARCHITECTURE §12 / §8.3 — Remote
 * OK forbids its logo) and no outbound links to the boards. The
 * design's "Coverage" column ("[N] companies") is also absent: a count
 * would need the API, and this page is static and signed-out.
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

const KIND_KEYS = {
  ats: { label: "sources.kinds.ats.label", credit: "sources.kinds.ats.credit" },
  board: { label: "sources.kinds.board.label", credit: "sources.kinds.board.credit" },
} as const;

// A dynamic template-literal key cannot satisfy the typed dictionary's
// literal key union (the established pattern — see
// components/public/landing-how-it-works.tsx's STEPS), so each kind's
// two keys are spelled out above.
function kindKeys(kind: SourceKind): (typeof KIND_KEYS)[SourceKind] {
  // eslint-disable-next-line security/detect-object-injection -- kind: SourceKind is a closed two-member union, never external input.
  return KIND_KEYS[kind];
}

const RULE_KEYS = [
  "sources.rules.disclose",
  "sources.rules.link",
  "sources.rules.asPublished",
  "sources.rules.noFullText",
  "sources.rules.refresh",
  "sources.rules.dedup",
] as const;

const CELL_CLASS = "border-b border-border px-4 py-3 align-top";
const CARD_HEADING_CLASS = "font-display text-xl text-text";
const CARD_BODY_CLASS = "text-[15px] leading-relaxed text-muted";

function SourcesTable({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className="overflow-x-auto rounded-[18px] border border-border bg-surface">
      <table className="w-full min-w-[520px] border-collapse text-sm text-muted">
        <caption className="sr-only">{t(locale, "content", "sources.table.caption")}</caption>
        <thead>
          <tr>
            {(["source", "type", "credit"] as const).map((column) => (
              <th key={column} scope="col" className={`${CELL_CLASS} text-left font-semibold text-text`}>
                {t(locale, "content", `sources.table.${column}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {JOB_SOURCES.map((source) => (
            <tr key={source.name}>
              <th scope="row" className={`${CELL_CLASS} text-left font-semibold text-text`}>
                {source.name}
              </th>
              <td className={CELL_CLASS}>{t(locale, "content", kindKeys(source.kind).label)}</td>
              <td className={CELL_CLASS}>{t(locale, "content", kindKeys(source.kind).credit)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function SourceRules({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section className={CARD_CLASS}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "sources.rules.heading")}</h2>
      <ul className={`flex list-disc flex-col gap-2 pl-5 ${CARD_BODY_CLASS}`}>
        {RULE_KEYS.map((key) => (
          <li key={key}>{t(locale, "content", key)}</li>
        ))}
      </ul>
    </section>
  );
}

export default async function SourcesPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return (
    <>
      <ContentPageHeader
        locale={locale}
        trailLabel={t(locale, "nav", "footer.sources")}
        heading={t(locale, "content", "sources.heading")}
        intro={t(locale, "content", "sources.intro")}
      />
      <div className="mx-auto flex max-w-[1200px] flex-col gap-6 px-5 pb-14 sm:px-6 min-[820px]:pb-[88px]">
        <SourcesTable locale={locale} />
        <div className="grid gap-5 [grid-template-columns:repeat(auto-fit,minmax(280px,1fr))]">
          <SourceRules locale={locale} />
          <section className={CARD_CLASS}>
            <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "sources.notUsed.heading")}</h2>
            <p className={CARD_BODY_CLASS}>{t(locale, "content", "sources.notUsed.body")}</p>
          </section>
          <section className={CARD_CLASS}>
            <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "sources.removal.heading")}</h2>
            <p className={CARD_BODY_CLASS}>{t(locale, "content", "sources.removal.body")}</p>
            {/*
             * The removal contact: PRD F9 requires one of this page and
             * the footer to carry it, and both now do — the footer's
             * "Remove my company" link and this button are the same
             * address (web/content/legal/terms.*.md §1 and §12,
             * "hola@techlatam.dev", which is where WP07's footer takes
             * it from too). Stated in this WP's handover note.
             */}
            <a
              href="mailto:hola@techlatam.dev"
              className="inline-flex min-h-11 w-max items-center rounded-[8px] bg-accent px-4 py-2.5 text-sm font-semibold text-inverse-text"
            >
              {t(locale, "content", "sources.removal.cta")}
            </a>
          </section>
        </div>
      </div>
    </>
  );
}
