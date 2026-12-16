import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { reveal, staggerDelay } from "./reveal";
import { SECTION_INNER, SectionHeading } from "./section-heading";

type StepKey = "step1" | "step2" | "step3";
const STEP_KEYS: readonly StepKey[] = ["step1", "step2", "step3"];

export function LandingHowItWorks({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section id="how" className="scroll-mt-[84px] bg-bg">
      <div className={`${SECTION_INNER} gap-10`}>
        <SectionHeading
          eyebrow={t(locale, "landing", "howItWorks.eyebrow")}
          heading={t(locale, "landing", "howItWorks.heading")}
          reveal="right"
        />
        <div className="grid gap-5 [grid-template-columns:repeat(auto-fit,minmax(260px,1fr))]">
          {STEP_KEYS.map((key, i) => (
            <Step key={key} locale={locale} stepKey={key} index={i} />
          ))}
        </div>
      </div>
    </section>
  );
}

function Step({
  locale,
  stepKey,
  index,
}: {
  readonly locale: Locale;
  readonly stepKey: StepKey;
  readonly index: number;
}): React.ReactElement {
  // A dynamic template-literal key can't satisfy the typed dictionary's
  // literal key union (the point of that typing — see theme-menu.tsx's
  // LABEL_KEY for the established pattern), so each of the three steps'
  // three keys is spelled out here.
  // eslint-disable-next-line security/detect-object-injection -- stepKey: StepKey is a closed three-member union, never external input.
  const step = STEPS[stepKey];
  // eslint-disable-next-line security/detect-object-injection -- stepKey: StepKey is a closed three-member union, never external input.
  const Illustration = ILLUSTRATIONS[stepKey];
  return (
    <div
      {...reveal("up", staggerDelay(index, 120, 100, 320))}
      className="flex flex-col gap-3.5 rounded-[18px] border border-border bg-surface p-7"
    >
      <div className="rounded-[12px] bg-panel p-3.5">
        <Illustration />
      </div>
      <span className="font-display text-[28px] leading-none font-bold text-accent-text">
        {t(locale, "landing", step.number)}
      </span>
      <h3 className="font-display text-xl leading-[normal] font-bold text-text">{t(locale, "landing", step.title)}</h3>
      <p className="text-[15px] leading-[1.6] text-muted">{t(locale, "landing", step.body)}</p>
    </div>
  );
}

const STEPS = {
  step1: {
    number: "howItWorks.steps.step1.number",
    title: "howItWorks.steps.step1.title",
    body: "howItWorks.steps.step1.body",
  },
  step2: {
    number: "howItWorks.steps.step2.number",
    title: "howItWorks.steps.step2.title",
    body: "howItWorks.steps.step2.body",
  },
  step3: {
    number: "howItWorks.steps.step3.number",
    title: "howItWorks.steps.step3.title",
    body: "howItWorks.steps.step3.body",
  },
} as const;

const SVG_CLASS = "block h-auto w-full";

// The three step drawings, point for point from Main.dc.html's `#how` cards. Decorative, so hidden from
// assistive technology; every colour is a token class (fill-*, stroke-*), never a literal.
function CvToProfile(): React.ReactElement {
  return (
    <svg aria-hidden="true" viewBox="0 0 240 110" className={SVG_CLASS}>
      <rect x="8" y="8" width="70" height="94" rx="8" className="fill-surface stroke-border" strokeWidth="1.5" />
      <g className="stroke-border" strokeWidth="5" strokeLinecap="round">
        <line x1="20" y1="28" x2="58" y2="28" />
        <line x1="20" y1="44" x2="66" y2="44" />
        <line x1="20" y1="58" x2="62" y2="58" />
        <line x1="20" y1="72" x2="50" y2="72" />
      </g>
      <path d="M92 55 h38" className="stroke-accent" strokeWidth="2.5" strokeLinecap="round" />
      <path d="M124 48 l8 7 -8 7" fill="none" className="stroke-accent" strokeWidth="2.5" strokeLinecap="round" />
      <rect x="146" y="18" width="84" height="22" rx="11" className="fill-accent-soft" />
      <rect x="146" y="46" width="66" height="22" rx="11" className="fill-accent-soft" />
      <rect x="146" y="74" width="76" height="22" rx="11" className="fill-accent-soft" />
      <g className="fill-accent">
        <circle cx="158" cy="29" r="4" />
        <circle cx="158" cy="57" r="4" />
        <circle cx="158" cy="85" r="4" />
      </g>
    </svg>
  );
}

function GlobeToFilter(): React.ReactElement {
  return (
    <svg aria-hidden="true" viewBox="0 0 240 110" className={SVG_CLASS}>
      <g fill="none" className="stroke-border" strokeWidth="1.5">
        <circle cx="56" cy="55" r="44" />
        <ellipse cx="56" cy="55" rx="18" ry="44" />
        <ellipse cx="56" cy="55" rx="44" ry="16" />
      </g>
      <g className="fill-accent">
        <circle cx="34" cy="36" r="4" />
        <circle cx="78" cy="40" r="4" />
        <circle cx="62" cy="76" r="4" />
      </g>
      <path
        d="M112 30 h58 l-20 26 v22 l-18 10 v-32 z"
        className="fill-accent-soft stroke-accent"
        strokeWidth="2"
        strokeLinejoin="round"
      />
      <circle cx="206" cy="58" r="22" className="fill-accent" />
      <path
        d="M196 58 l7 7 13-14"
        fill="none"
        className="stroke-on-accent"
        strokeWidth="3"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

const BARS: readonly { readonly y: number; readonly fill: number | null }[] = [
  { y: 20, fill: 104 },
  { y: 44, fill: 92 },
  { y: 68, fill: null },
  { y: 92, fill: 60 },
];

function ScoreBreakdown(): React.ReactElement {
  return (
    <svg aria-hidden="true" viewBox="0 0 240 110" className={SVG_CLASS}>
      <circle cx="50" cy="55" r="38" fill="none" className="stroke-chip" strokeWidth="10" />
      <circle
        cx="50"
        cy="55"
        r="38"
        fill="none"
        className="stroke-accent"
        strokeWidth="10"
        strokeDasharray="196 239"
        transform="rotate(-90 50 55)"
        strokeLinecap="round"
      />
      <text x="50" y="62" textAnchor="middle" className="fill-text font-display" fontWeight="700" fontSize="22">
        82
      </text>
      {BARS.map(({ y, fill }) => (
        <g key={y}>
          <rect x="110" y={y} width="120" height="10" rx="5" className={fill === null ? "fill-accent" : "fill-chip"} />
          {fill === null ? null : <rect x="110" y={y} width={fill} height="10" rx="5" className="fill-accent" />}
        </g>
      ))}
    </svg>
  );
}

const ILLUSTRATIONS = { step1: CvToProfile, step2: GlobeToFilter, step3: ScoreBreakdown } as const;
