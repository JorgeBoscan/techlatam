"use client";

import { usePathname, useRouter } from "next/navigation";
import { createContext, type ReactElement, type ReactNode, useContext, useEffect, useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useSession } from "@/lib/queries/me";

import {
  ONBOARDING_STEPS,
  onboardingRedirect,
  type OnboardingStep,
  redirectHref,
  stepFromPathname,
  stepNumber,
  todayPath,
} from "./onboarding-steps";

/**
 * Lets a step announce the step it is about to `router.push` to,
 * before the push lands (review cycle 2, finding 1). Without this, the
 * guard below derives `requested` from `usePathname()`, which still
 * names the step being LEFT until the route transition commits; a
 * mutation whose own hook-level `onSuccess` invalidates the session
 * query (`useUpdatePreferences`, `src/lib/queries/me.ts`) usually wins
 * that race against the slower route transition, so the shell can
 * re-render on the OLD pathname with a session that already satisfies
 * rule 1 — "both halves done, not asking for step 3" — and send the
 * user to Today before the push to step 3 ever lands.
 *
 * Defaults to a no-op so a form rendered outside `OnboardingShell` (as
 * `preferences-form.test.tsx` does, standalone) is unaffected; the real
 * effect only exists once `OnboardingShell` provides it.
 */
const OnboardingNavigationContext = createContext<(step: OnboardingStep) => void>(() => {
  /* no-op outside OnboardingShell */
});

/** Call with the step a submit handler's `onSuccess` is about to `router.push` to. */
export function useAnnounceOnboardingNavigation(): (step: OnboardingStep) => void {
  return useContext(OnboardingNavigationContext);
}

const STEP_LABEL_KEYS = {
  profile: "progress.profile",
  preferences: "progress.preferences",
  list: "progress.list",
} as const;

type StepState = "current" | "done" | "upcoming";

function stepState(candidate: OnboardingStep, current: number): StepState {
  if (stepNumber(candidate) === current) return "current";
  return stepNumber(candidate) < current ? "done" : "upcoming";
}

/**
 * The progress indicator (F9): one markup for every viewport — the dots
 * and the "Step 2 of 3" line are the same elements on a phone and on a
 * desktop, only their spacing differs — and announced, not decorative:
 * the list is a navigation landmark with an accessible name, the current
 * item carries `aria-current="step"`, and the step/total sentence is
 * real text rather than a visual-only progress bar.
 */
export function OnboardingProgress({ locale, step }: Readonly<{ locale: Locale; step: OnboardingStep }>): ReactElement {
  const current = stepNumber(step);
  return (
    <nav aria-label={t(locale, "onboarding", "progress.label")} className="flex flex-col gap-2">
      <ol className="flex items-center gap-2">
        {ONBOARDING_STEPS.map((candidate) => {
          const state = stepState(candidate, current);
          const isCurrent = state === "current";
          return (
            <li
              key={candidate}
              aria-current={isCurrent ? "step" : undefined}
              data-testid={`onboarding-step-${candidate}`}
              data-state={state}
              className="flex min-w-0 flex-1 flex-col gap-1"
            >
              <span
                aria-hidden="true"
                className={state === "upcoming" ? "h-1.5 rounded-full bg-chip" : "h-1.5 rounded-full bg-accent"}
              />
              <span className={isCurrent ? "truncate text-sm font-semibold text-text" : "truncate text-sm text-muted"}>
                {/* eslint-disable-next-line security/detect-object-injection -- `candidate` comes from the fixed ONBOARDING_STEPS list above, never request input. */}
                {t(locale, "onboarding", STEP_LABEL_KEYS[candidate])}
              </span>
            </li>
          );
        })}
      </ol>
      <p data-testid="onboarding-progress-text" className="text-sm text-muted">
        {t(locale, "onboarding", "progress.step", { current, total: ONBOARDING_STEPS.length })}
      </p>
    </nav>
  );
}

/**
 * The frame the three steps live in (T064): the progress indicator, the
 * way out, and the guard that keeps a user from landing on a step their
 * account is not ready for.
 *
 * The guard reads the session's `onboarding` object — the server's view
 * of what the account holds — so it gives the same answer on a second
 * device as on the one the user started on. While the session is still
 * loading it renders the loading line rather than step 1, so no step
 * flashes before the state resolves.
 */
export function OnboardingShell({ locale, children }: Readonly<{ locale: Locale; children: ReactNode }>): ReactElement {
  const router = useRouter();
  const pathname = usePathname();
  const session = useSession();
  const pathStep = stepFromPathname(pathname) ?? "profile";
  // `announcedStep` wins over the pathname while a route transition is
  // in flight (see `OnboardingNavigationContext` above); it clears once
  // the pathname catches up to it, below.
  const [announcedStep, setAnnouncedStep] = useState<OnboardingStep | undefined>(undefined);
  const step = announcedStep ?? pathStep;
  const target = session.data ? onboardingRedirect(session.data.onboarding, step) : undefined;

  useEffect(() => {
    if (announcedStep !== undefined && pathStep === announcedStep) {
      setAnnouncedStep(undefined);
    }
  }, [announcedStep, pathStep]);

  useEffect(() => {
    if (target !== undefined) {
      router.replace(redirectHref(locale, target));
    }
  }, [target, router, locale]);

  if (session.data === undefined || target !== undefined) {
    return (
      <p data-testid="onboarding-loading" className="p-4 text-sm text-muted">
        {t(locale, "onboarding", "loading")}
      </p>
    );
  }

  return (
    <OnboardingNavigationContext.Provider value={setAnnouncedStep}>
      <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 px-4 py-6">
        <OnboardingProgress locale={locale} step={step} />
        {children}
        <a
          href={todayPath(locale)}
          data-testid="onboarding-leave"
          className="inline-flex min-h-11 items-center self-start text-sm font-medium text-accent-text underline"
        >
          {t(locale, "onboarding", "leave")}
        </a>
      </div>
    </OnboardingNavigationContext.Provider>
  );
}
