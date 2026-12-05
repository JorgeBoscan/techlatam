import { type Locale, localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

/**
 * The three onboarding steps (F9), in their fixed order. Step order is
 * part of the product, not a layout detail, so it lives here and both
 * the progress indicator and the guard read it from one place.
 */
export const ONBOARDING_STEPS = ["profile", "preferences", "list"] as const;

export type OnboardingStep = (typeof ONBOARDING_STEPS)[number];

/** The session's `onboarding` object (WP03's shape) — never a local "skipped" flag. */
export type OnboardingState = components["schemas"]["Session"]["onboarding"];

/** The query flag a back or progress link adds: the user is editing a finished step, so no resume redirect. */
export const EDIT_PARAM = "edit";

/**
 * Where a step lives. Step 1 is the group's index route, so it has no segment of its own. `editing` marks a back or
 * progress link to a finished step, which onboardingRedirect then leaves alone.
 */
export function stepPath(locale: Locale, step: OnboardingStep, editing = false): string {
  const root = `${localePath(locale)}/onboarding`;
  const path = step === "profile" ? root : `${root}/${step}`;
  return editing ? `${path}?${EDIT_PARAM}=1` : path;
}

export function todayPath(locale: Locale): string {
  return `${localePath(locale)}/today`;
}

/** The step a pathname renders, or `undefined` for a path outside onboarding. */
export function stepFromPathname(pathname: string): OnboardingStep | undefined {
  const segments = pathname.split("/").filter((segment) => segment.length > 0);
  const index = segments.indexOf("onboarding");
  if (index === -1) return undefined;
  const rest = segments[index + 1];
  if (rest === undefined) return "profile";
  return ONBOARDING_STEPS.find((step) => step === rest);
}

/** 1-based position, for "Step {current} of {total}". */
export function stepNumber(step: OnboardingStep): number {
  return ONBOARDING_STEPS.indexOf(step) + 1;
}

export type RedirectTarget = OnboardingStep | "today";

/**
 * Where a user whose account holds `state` must actually be when they ask
 * for `requested` (T064). Returning `undefined` means "stay here".
 *
 * Derived from the session, never from a local flag, so a user who skips
 * step 1 on a phone sees the same thing on a laptop (data-model.md,
 * Onboarding).
 *
 * Two rules, and the asymmetry between them is deliberate:
 *
 * 1. A user who already has both halves and asks for step 1 or 2 has
 *    finished onboarding and is sent to Today rather than walked through
 *    it again.
 * 2. Step 3 is *not* covered by rule 1 — it is where "Go to Today" lives,
 *    so the user who has just completed step 2 (and therefore now holds
 *    both halves) must be able to see it. Step 3 needs preferences to
 *    rank anything, so without them the user goes back to the step that
 *    is missing: step 2, or step 1 when nothing has been done at all.
 *
 * A missing profile alone never redirects: skipping step 1 is a
 * legitimate path (F9, T068), and preferences alone produce a list.
 */
export function onboardingRedirect(
  state: OnboardingState,
  requested: OnboardingStep,
  editing = false,
): RedirectTarget | undefined {
  if (requested === "list") {
    // Step 3 needs preferences; without them, back to the first step not done.
    return state.has_preferences ? undefined : firstUnfinishedStep(state);
  }
  if (state.has_profile && state.has_preferences) {
    return "today";
  }
  // Resume: entering onboarding with the profile done but no preferences goes on at step 2. A back or progress link
  // (editing) still reaches step 1.
  if (requested === "profile" && !editing && state.has_profile) {
    return "preferences";
  }
  return undefined;
}

/** The first step the account has not done, in step order; `undefined` once both halves are there. */
export function firstUnfinishedStep(state: OnboardingState): OnboardingStep | undefined {
  if (!state.has_profile) return "profile";
  if (!state.has_preferences) return "preferences";
  return undefined;
}

/**
 * Where a user lands right after signing in, instead of Today; `undefined` means Today. Only missing preferences
 * send a user back: a skipped profile is legitimate (PRD F9), and Today explains it.
 */
export function signInLanding(state: OnboardingState): OnboardingStep | undefined {
  return state.has_preferences ? undefined : firstUnfinishedStep(state);
}

/** The href `onboardingRedirect`'s answer corresponds to. */
export function redirectHref(locale: Locale, target: RedirectTarget): string {
  return target === "today" ? todayPath(locale) : stepPath(locale, target);
}
