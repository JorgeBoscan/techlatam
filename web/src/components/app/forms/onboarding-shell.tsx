"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { createContext, type ReactElement, type ReactNode, Suspense, useContext, useEffect, useState } from "react";

import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useProfile, useSession } from "@/lib/queries/me";

import {
  EDIT_PARAM,
  isTwoStep,
  METHOD_PARAM,
  onboardingRedirect,
  type OnboardingStep,
  pathSteps,
  redirectHref,
  stepFromPathname,
  stepNumber,
  totalSteps,
  twoStepMethod,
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

function stepState(candidate: OnboardingStep, step: OnboardingStep, twoStep: boolean): StepState {
  if (candidate === step) return "current";
  return stepNumber(candidate, twoStep) < stepNumber(step, twoStep) ? "done" : "upcoming";
}

/**
 * The progress block (F9, `Onboarding.dc.html`): the step's name at the left and "Step n of m" at the right on one
 * baseline, then one 6 px segment per step of the path (two or three), `accent` for the steps reached and `line` for the rest. One markup at every
 * width. The group is a labelled landmark and the sentence is real text; the segments only repeat it, so they are
 * hidden from assistive technology.
 */
export function OnboardingProgress({
  locale,
  step,
  twoStep = false,
}: Readonly<{ locale: Locale; step: OnboardingStep; twoStep?: boolean }>): ReactElement {
  const current = stepNumber(step, twoStep);
  return (
    <div role="group" aria-label={t(locale, "onboarding", "progress.label")} className="flex flex-col gap-2.5">
      <div className="flex items-baseline justify-between gap-2">
        <strong className="text-sm text-text">
          {/* eslint-disable-next-line security/detect-object-injection -- `step` is one of the three fixed OnboardingStep values. */}
          {t(locale, "onboarding", STEP_LABEL_KEYS[step])}
        </strong>
        <span data-testid="onboarding-progress-text" className="text-[13px] text-muted">
          {t(locale, "onboarding", "progress.step", { current, total: totalSteps(twoStep) })}
        </span>
      </div>
      <div aria-hidden="true" className="flex gap-1.5">
        {pathSteps(twoStep).map((candidate) => {
          const state = stepState(candidate, step, twoStep);
          return (
            <span
              key={candidate}
              data-testid={`onboarding-step-${candidate}`}
              data-state={state}
              className={cn("h-1.5 flex-1 rounded-[3px]", state === "upcoming" ? "bg-border" : "bg-accent")}
            />
          );
        })}
      </div>
    </div>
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
/** useSearchParams needs a Suspense boundary at prerender; its fallback is the shell's own loading line. */
export function OnboardingShell({ locale, children }: Readonly<{ locale: Locale; children: ReactNode }>): ReactElement {
  return (
    <Suspense fallback={<OnboardingLoading locale={locale} />}>
      <GuardedOnboarding locale={locale}>{children}</GuardedOnboarding>
    </Suspense>
  );
}

function OnboardingLoading({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <p data-testid="onboarding-loading" className="p-4 text-sm text-muted">
      {t(locale, "onboarding", "loading")}
    </p>
  );
}

function GuardedOnboarding({ locale, children }: Readonly<{ locale: Locale; children: ReactNode }>): ReactElement {
  const router = useRouter();
  const pathname = usePathname();
  const session = useSession();
  const pathStep = stepFromPathname(pathname) ?? "profile";
  // `announcedStep` wins over the pathname while a route transition is
  // in flight (see `OnboardingNavigationContext` above); it clears once
  // the pathname catches up to it, below.
  const [announcedStep, setAnnouncedStep] = useState<OnboardingStep | undefined>(undefined);
  const step = announcedStep ?? pathStep;
  // From the router, not window.location: during a client-side navigation the address bar still shows the old URL
  // while the new step first renders.
  const params = useSearchParams();
  const editing = params.has(EDIT_PARAM);
  const profile = useProfile();
  // Decide only on settled data: right after a save the session and profile are being refetched, and a stale
  // "incomplete" must not send the user back from the step the save just opened.
  const settled = !session.isFetching && !profile.isFetching;
  const onboarding = session.data?.onboarding;
  const target =
    onboarding && settled ? onboardingRedirect(step, { state: onboarding, profile: profile.data, editing }) : undefined;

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

  if (onboarding === undefined || profile.isLoading || target !== undefined) {
    return <OnboardingLoading locale={locale} />;
  }
  const twoStep = isTwoStep(step, twoStepMethod(params.get(METHOD_PARAM)), onboarding);

  return (
    <OnboardingNavigationContext.Provider value={setAnnouncedStep}>
      <div className="mx-auto w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-10">
        <div className="mx-auto flex max-w-[900px] flex-col gap-6">
          <OnboardingProgress locale={locale} step={step} twoStep={twoStep} />
          {children}
        </div>
      </div>
    </OnboardingNavigationContext.Provider>
  );
}
