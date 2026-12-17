"use client";

import "./ai-run-progress.css";

import { type ReactElement, useEffect, useState } from "react";

import { CheckIcon } from "@/components/shell/icons";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { ProgressSteps, StepState } from "./ai-run-state";

type StepName = "reading" | "ranking";

const MARKER: Record<StepState, string> = {
  pending: "border-border bg-surface",
  active: "border-accent bg-accent-soft",
  done: "border-accent bg-accent text-on-accent",
};
const LABEL: Record<StepState, string> = {
  pending: "text-muted",
  active: "font-semibold text-accent-text",
  done: "text-text",
};

function Step({ locale, name, step }: Readonly<{ locale: Locale; name: StepName; step: StepState }>): ReactElement {
  const label = t(locale, "ai-run", `progress.${name}`);
  return (
    <li className="flex min-w-0 flex-1 flex-col gap-1.5" data-step={name} data-state={step}>
      <div className="flex items-center gap-2">
        <span
          aria-hidden="true"
          // eslint-disable-next-line security/detect-object-injection -- `step` is this module's closed union.
          className={`box-border flex size-5 shrink-0 items-center justify-center rounded-full border ${MARKER[step]}`}
        >
          {step === "done" && <CheckIcon className="size-3" />}
        </span>
        {/* eslint-disable-next-line security/detect-object-injection -- `step` is this module's closed union. */}
        <span className={`text-[13px] ${LABEL[step]}`}>{label}</span>
        <span className="sr-only">{t(locale, "ai-run", `progress.step.${step}`)}</span>
      </div>
      <div aria-hidden="true" className="h-1 overflow-hidden rounded-full bg-chip">
        {step === "active" && <div className="ai-run-progress-bar" />}
        {step === "done" && <div className="h-full w-full rounded-full bg-accent" />}
      </div>
    </li>
  );
}

/**
 * The running card's tracker (FR-009, FR-010), in the place of AIRunStates.dc.html:49's "Progress" box (no render shows
 * the steps: built from that box's frame and the design tokens). It only draws the steps it is given; a polite live
 * region says which one is active, then "Finished".
 */
export function AiRunProgress({
  locale,
  steps,
  finished,
}: Readonly<{
  locale: Locale;
  steps: ProgressSteps;
  finished: boolean;
}>): ReactElement {
  let announce = "";
  if (finished) announce = t(locale, "ai-run", "progress.finished");
  else if (steps.reading === "active") announce = t(locale, "ai-run", "progress.announce.reading");
  else if (steps.ranking === "active") announce = t(locale, "ai-run", "progress.announce.ranking");
  // The region mounts empty and takes its text after: some screen readers skip text that is there at mount.
  const [said, setSaid] = useState("");
  useEffect(() => {
    setSaid(announce);
  }, [announce]);
  return (
    <div
      data-testid="ai-run-progress"
      className="box-border flex w-full flex-col gap-3 rounded-xl border border-border bg-panel p-3 min-[641px]:w-[320px]"
    >
      <ol
        aria-label={t(locale, "ai-run", "progress.label")}
        className="m-0 flex list-none flex-col gap-3 p-0 min-[641px]:flex-row min-[641px]:gap-4"
      >
        {steps.reading !== undefined && <Step locale={locale} name="reading" step={steps.reading} />}
        <Step locale={locale} name="ranking" step={steps.ranking} />
      </ol>
      {finished && (
        <p className="m-0 text-[13px] font-semibold text-accent-text">{t(locale, "ai-run", "progress.finished")}</p>
      )}
      <span role="status" className="sr-only">
        {said}
      </span>
    </div>
  );
}
