import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { SectionHeading } from "./section-heading";

type StepKey = "step1" | "step2" | "step3";
const STEP_KEYS: readonly StepKey[] = ["step1", "step2", "step3"];

export function LandingHowItWorks({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section id="how" className="scroll-mt-20 bg-bg">
      <div className="mx-auto flex max-w-[1200px] flex-col gap-10 px-5 py-14 sm:px-6 min-[820px]:py-[88px]">
        <SectionHeading
          eyebrow={t(locale, "landing", "howItWorks.eyebrow")}
          heading={t(locale, "landing", "howItWorks.heading")}
        />
        <div className="grid gap-5 [grid-template-columns:repeat(auto-fit,minmax(260px,1fr))]">
          {STEP_KEYS.map((key) => (
            <Step key={key} locale={locale} stepKey={key} />
          ))}
        </div>
      </div>
    </section>
  );
}

function Step({ locale, stepKey }: { readonly locale: Locale; readonly stepKey: StepKey }): React.ReactElement {
  // A dynamic template-literal key can't satisfy the typed dictionary's
  // literal key union (the point of that typing — see theme-menu.tsx's
  // LABEL_KEY for the established pattern), so each of the three steps'
  // three keys is spelled out here.
  // eslint-disable-next-line security/detect-object-injection -- stepKey: StepKey is a closed three-member union, never external input.
  const step = STEPS[stepKey];
  return (
    <div className="flex flex-col gap-3.5 rounded-[18px] border border-border bg-surface p-7">
      <span className="font-display text-[28px] font-bold leading-none text-accent-text">
        {t(locale, "landing", step.number)}
      </span>
      <h3 className="font-display text-xl text-text">{t(locale, "landing", step.title)}</h3>
      <p className="text-[15px] leading-relaxed text-muted">{t(locale, "landing", step.body)}</p>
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
