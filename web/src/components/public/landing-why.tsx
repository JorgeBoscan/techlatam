import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { Pill, SectionHeading } from "./section-heading";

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

export function LandingWhy({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section className="bg-bg">
      <div className="mx-auto flex max-w-[1200px] flex-col gap-9 px-5 py-14 sm:px-6 min-[820px]:py-[88px]">
        <SectionHeading eyebrow={t(locale, "landing", "why.eyebrow")} heading={t(locale, "landing", "why.heading")} />
        <div className="grid gap-5 [grid-template-columns:repeat(auto-fit,minmax(280px,1fr))]">
          {CARD_KEYS.map((key) => (
            <WhyCard key={key} locale={locale} cardKey={key} />
          ))}
        </div>
      </div>
    </section>
  );
}

function WhyCard({ locale, cardKey }: { readonly locale: Locale; readonly cardKey: CardKey }): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- cardKey: CardKey is a closed four-member union, never external input.
  const copy = CARD_COPY[cardKey];
  return (
    <div className="flex flex-col overflow-hidden rounded-[18px] border border-border bg-surface">
      <div className="flex h-[192px] flex-col items-center justify-center gap-2.5 border-b border-border bg-panel p-5 text-center">
        <WhyCardMedia locale={locale} cardKey={cardKey} />
      </div>
      <div className="flex flex-col gap-2 p-5.5">
        <h3 className="font-display text-xl text-text">{t(locale, "landing", copy.title)}</h3>
        <p className="text-[15px] leading-relaxed text-muted">{t(locale, "landing", copy.body)}</p>
      </div>
    </div>
  );
}

/**
 * Card 2's media ("Every source shown") is the one spot this grid
 * diverges from docs/design/pages/Main.dc.html: the design's version
 * shows a fictitious job title, company and a "View posting" link.
 * C-004 forbids job titles, descriptions or links on a public page even
 * when fictional — see landing-hero.tsx's file comment. Replaced with an
 * inert example tag and source credit, never a specific role.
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
    <div className="flex flex-wrap items-center justify-center gap-2">
      <span className="rounded-[6px] border border-dashed border-border px-2 py-1 font-mono text-[11px] text-muted">
        {t(locale, "landing", "why.cards.card2.exampleTag")}
      </span>
      <span className="text-xs text-muted">{t(locale, "landing", "why.cards.card2.exampleSource")}</span>
    </div>
  );
}

function PrivacyExample({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className="flex flex-col items-center gap-2.5">
      <div className="flex items-center gap-2 text-[13px] font-semibold">
        <span className="rounded-[8px] border border-border bg-panel px-2.5 py-1.5 text-muted line-through">
          {t(locale, "landing", "why.cards.card3.cvCrossedOut")}
        </span>
        <Pill tone="positive" text={t(locale, "landing", "why.cards.card3.profilePill")} />
      </div>
      <span className="text-xs text-muted">{t(locale, "landing", "why.cards.card3.caption")}</span>
    </div>
  );
}

function ScoreBreakdownExample({ locale }: { readonly locale: Locale }): React.ReactElement {
  const rows: {
    labelKey:
      | "why.cards.card4.rowSkills"
      | "why.cards.card4.rowSeniority"
      | "why.cards.card4.rowSalary"
      | "why.cards.card4.rowLanguages";
    width: string;
  }[] = [
    { labelKey: "why.cards.card4.rowSkills", width: "80%" },
    { labelKey: "why.cards.card4.rowSeniority", width: "100%" },
    { labelKey: "why.cards.card4.rowSalary", width: "100%" },
    { labelKey: "why.cards.card4.rowLanguages", width: "60%" },
  ];
  return (
    <div className="flex w-full flex-col gap-2 text-left">
      {rows.map((row) => (
        <div key={row.labelKey} className="flex items-center gap-2.5 text-xs">
          <span className="w-18 flex-none text-muted">{t(locale, "landing", row.labelKey)}</span>
          <div className="h-2 flex-1 rounded-full bg-chip">
            <div className="h-2 rounded-full bg-accent" style={{ width: row.width }} />
          </div>
        </div>
      ))}
    </div>
  );
}
