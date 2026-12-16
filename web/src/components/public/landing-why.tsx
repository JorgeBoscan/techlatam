import type { CSSProperties } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { reveal, staggerDelay } from "./reveal";
import { Pill, SECTION_INNER, SectionHeading } from "./section-heading";

type CardKey = "card1" | "card2" | "card3" | "card4";
const CARD_KEYS: readonly CardKey[] = ["card1", "card2", "card3", "card4"];

// A dynamic template-literal key can't satisfy the typed dictionary's
// literal key union (the established pattern — see theme-menu.tsx's
// LABEL_KEY), so each card's title/body is spelled out here.
const CARD_COPY = {
  card1: { title: "why.cards.card1.title", body: "why.cards.card1.body" },
  card2: { title: "why.cards.card2.title", body: "why.cards.card2.body" },
  card3: { title: "why.cards.card3.title", body: "why.cards.card3.body" },
  card4: { title: "why.cards.card4.title", body: "why.cards.card4.body" },
} as const;

// Each card's panel has its own pattern of `pattern-line` lines (Main.dc.html), drawn in CSS.
const LINE = "var(--color-pattern-line)";
const PANEL_PATTERN: Record<CardKey, CSSProperties> = {
  card1: { backgroundImage: `radial-gradient(${LINE} 1.3px, transparent 1.6px)`, backgroundSize: "16px 16px" },
  card2: { backgroundImage: `repeating-linear-gradient(135deg, ${LINE} 0 1px, transparent 1px 14px)` },
  card3: {
    backgroundImage: `linear-gradient(${LINE} 1px, transparent 1px), linear-gradient(90deg, ${LINE} 1px, transparent 1px)`,
    backgroundSize: "22px 22px",
    backgroundPosition: "-1px -1px",
  },
  card4: { backgroundImage: `repeating-radial-gradient(circle at 100% 100%, ${LINE} 0 1px, transparent 1px 18px)` },
};

export function LandingWhy({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section aria-label={t(locale, "landing", "why.eyebrow")} className="border-y border-border bg-panel">
      <div className={`${SECTION_INNER} gap-9`}>
        <SectionHeading
          eyebrow={t(locale, "landing", "why.eyebrow")}
          heading={t(locale, "landing", "why.heading")}
          reveal="right"
        />
        <div className="grid grid-cols-1 gap-5 min-[641px]:grid-cols-2 min-[1001px]:grid-cols-4">
          {CARD_KEYS.map((key, i) => (
            <WhyCard key={key} locale={locale} cardKey={key} index={i} />
          ))}
        </div>
      </div>
    </section>
  );
}

function WhyCard({
  locale,
  cardKey,
  index,
}: {
  readonly locale: Locale;
  readonly cardKey: CardKey;
  readonly index: number;
}): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- cardKey: CardKey is a closed four-member union, never external input.
  const copy = CARD_COPY[cardKey];
  return (
    <div
      {...reveal("up", staggerDelay(index, 120, 100, 420))}
      className="flex flex-col overflow-hidden rounded-[18px] border border-border bg-surface"
    >
      <div
        className="box-border flex h-[192px] flex-col justify-center border-b border-border bg-panel px-[18px] py-5"
        // eslint-disable-next-line security/detect-object-injection -- cardKey: CardKey is a closed four-member union, never external input.
        style={PANEL_PATTERN[cardKey]}
      >
        <div className="box-border flex min-h-0 flex-[1_1_auto] flex-col items-center justify-center gap-2.5 rounded-[12px] border border-border bg-surface px-4 py-3.5 text-center">
          <WhyCardMedia locale={locale} cardKey={cardKey} />
        </div>
      </div>
      <div className="flex flex-[1_1_auto] flex-col gap-2 p-[22px]">
        <h3 className="font-display text-xl leading-[normal] font-bold">{t(locale, "landing", copy.title)}</h3>
        <p className="text-[15px] leading-[1.6] text-muted">{t(locale, "landing", copy.body)}</p>
      </div>
    </div>
  );
}

/**
 * The example inside each card. Card 2's job is illustrative (FR-012, maintainer decision 2026-12-04):
 * the design's job card, with a role family instead of a job title, the design's own "Company A" and the
 * source platform's name. Its "View posting" goes to Sign in, so no job link exists on a public page.
 */
function WhyCardMedia({ locale, cardKey }: { readonly locale: Locale; readonly cardKey: CardKey }): React.ReactElement {
  if (cardKey === "card1") {
    return <EligibilityExample locale={locale} />;
  }
  if (cardKey === "card2") {
    return <SourceExample locale={locale} />;
  }
  if (cardKey === "card3") {
    return <PrivacyExample locale={locale} />;
  }
  return <ScoreBreakdownExample locale={locale} />;
}

function EligibilityExample({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <>
      <Pill tone="neutral" strikethrough text={t(locale, "landing", "why.cards.card1.ineligible")} />
      <Pill tone="positive" text={t(locale, "landing", "why.cards.card1.eligible")} />
    </>
  );
}

function SourceExample({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <>
      <div className="flex min-w-0 flex-col items-center gap-0.5 text-center">
        <strong className="text-sm leading-[normal]">{t(locale, "landing", "why.cards.card2.jobTitle")}</strong>
        <span className="text-xs leading-[normal] text-muted">{t(locale, "landing", "why.cards.card2.jobMeta")}</span>
      </div>
      <div className="flex flex-wrap items-center justify-center gap-2">
        <span className="rounded-md border border-dashed border-border px-2 py-1 font-mono text-[11px] leading-[normal] whitespace-nowrap text-muted">
          {t(locale, "landing", "why.cards.card2.via")}
        </span>
        {/* The look is the design's 12 px bordered link; the box is 44 px high (NFR-003) and the negative
            margins give the extra back, so the card keeps the design's height (Landing.md, A3). */}
        <a href={`/${locale}/sign-in`} className="-my-2.5 inline-flex min-h-11 items-center">
          <span className="inline-flex items-center gap-1 rounded-lg border border-border px-2.5 py-1 text-xs leading-[normal] font-semibold whitespace-nowrap text-accent-text">
            {t(locale, "landing", "why.cards.card2.view")}
            <svg
              aria-hidden="true"
              width="12"
              height="12"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.6"
              strokeLinecap="round"
            >
              <path d="M7 17L17 7M9 7h8v8" />
            </svg>
          </span>
        </a>
      </div>
    </>
  );
}

function PrivacyExample({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <>
      <div className="flex flex-nowrap items-center gap-2 text-[13px] leading-[normal] font-semibold">
        <span className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-panel px-2.5 py-1.5 whitespace-nowrap text-muted">
          <svg
            aria-hidden="true"
            width="13"
            height="13"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
          >
            <path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z" />
            <path d="M14 3v6h6" />
          </svg>
          <span className="line-through">{t(locale, "landing", "why.cards.card3.cvCrossedOut")}</span>
        </span>
        <svg
          aria-hidden="true"
          width="16"
          height="16"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          className="flex-none text-muted"
        >
          <path d="M5 12h14M13 6l6 6-6 6" />
        </svg>
        <span className="inline-flex items-center gap-1.5 rounded-full bg-accent-soft px-2.5 py-1.5 whitespace-nowrap text-accent-text">
          <svg
            aria-hidden="true"
            width="13"
            height="13"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2.4"
          >
            <rect x="5" y="11" width="14" height="10" rx="2" />
            <path d="M8 11V8a4 4 0 0 1 8 0v3" />
          </svg>
          {t(locale, "landing", "why.cards.card3.profilePill")}
        </span>
      </div>
      <span className="text-xs leading-[normal] text-muted">{t(locale, "landing", "why.cards.card3.caption")}</span>
    </>
  );
}

type RowLabel = "rowSkills" | "rowSeniority" | "rowSalary" | "rowLanguages";
const SCORE_ROWS: readonly { readonly label: RowLabel; readonly percent: number; readonly value: string }[] = [
  { label: "rowSkills", percent: 80, value: "24/30" },
  { label: "rowSeniority", percent: 100, value: "15/15" },
  { label: "rowSalary", percent: 100, value: "10/10" },
  { label: "rowLanguages", percent: 60, value: "6/10" },
];
const ROW_LABEL_KEY = {
  rowSkills: "why.cards.card4.rowSkills",
  rowSeniority: "why.cards.card4.rowSeniority",
  rowSalary: "why.cards.card4.rowSalary",
  rowLanguages: "why.cards.card4.rowLanguages",
} as const;

// Illustrative figures, the design's own: they belong to no job.
function ScoreBreakdownExample({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className="flex w-full flex-col gap-2 text-left">
      {SCORE_ROWS.map((row) => (
        <div key={row.label} className="flex items-center gap-2.5 text-xs leading-[normal]">
          <span className="flex-none basis-[72px] text-muted">{t(locale, "landing", ROW_LABEL_KEY[row.label])}</span>
          <div className="h-2 flex-[1_1_auto] rounded-[4px] bg-chip">
            <div className="h-2 rounded-[4px] bg-accent" style={{ width: `${String(row.percent)}%` }} />
          </div>
          <span className="flex-none basis-[38px] text-right font-semibold">{row.value}</span>
        </div>
      ))}
    </div>
  );
}
