import { type Locale, localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

import { FORM_STEP1_REQUIRED } from "./required-profile";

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
 * progress link to a finished step, which onboardingRedirect then leaves alone; `method` is the two-step method that
 * step 1 shows as chosen.
 */
export function stepPath(locale: Locale, step: OnboardingStep, editing = false, method?: TwoStepMethod): string {
  const root = `${localePath(locale)}/onboarding`;
  const path = step === "profile" ? root : `${root}/${step}`;
  const query = [editing ? `${EDIT_PARAM}=1` : "", method ? `${METHOD_PARAM}=${method}` : ""].filter(Boolean);
  return query.length > 0 ? `${path}?${query.join("&")}` : path;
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

/** The profile document: only its stored fields decide which step is the first with something missing. */
export type StoredProfile = components["schemas"]["profile.v1"];

/** The `?method=` value step 1 writes (WP02's picker) when the person picked a way that leads to a two-step path. */
export const METHOD_PARAM = "method";
export type TwoStepMethod = "paste" | "connect";

export function twoStepMethod(value: string | null): TwoStepMethod | undefined {
  return value === "paste" || value === "connect" ? value : undefined;
}

/** The method a two-step account chose, read back from where its profile came from (for the list step's back link). */
export function methodOfSource(source: OnboardingState["profile_source"]): TwoStepMethod | undefined {
  if (source === "paste") return "paste";
  return source === "mcp" ? "connect" : undefined;
}

/**
 * Two steps (profile, first list) instead of three, derived from server state so a reload keeps it: on step 1 from the
 * `?method` the picker wrote, on the list from the account's `profile_source`. Preferences is only on the three-step
 * path; a two-step user who opens it to edit sees the three-step indicator.
 */
export function isTwoStep(step: OnboardingStep, method: TwoStepMethod | undefined, state: OnboardingState): boolean {
  if (step === "profile") return method !== undefined;
  if (step === "list") return methodOfSource(state.profile_source) !== undefined;
  return false;
}

/** The steps on the chosen path, in order. */
export function pathSteps(twoStep: boolean): readonly OnboardingStep[] {
  return twoStep ? ["profile", "list"] : ONBOARDING_STEPS;
}

/** 1-based position on the chosen path, for "Step {current} of {total}". */
export function stepNumber(step: OnboardingStep, twoStep = false): number {
  return pathSteps(twoStep).indexOf(step) + 1 || ONBOARDING_STEPS.indexOf(step) + 1;
}

export function totalSteps(twoStep: boolean): number {
  return pathSteps(twoStep).length;
}

export type RedirectTarget = OnboardingStep | "today";

function hasPointer(doc: StoredProfile | undefined, pointer: string): boolean {
  let node: unknown = doc;
  for (const key of pointer.slice(1).split("/")) {
    if (typeof node !== "object" || node === null || !Object.hasOwn(node, key)) return false;
    node = Reflect.get(node, key) as unknown;
  }
  return Array.isArray(node) ? node.length > 0 : node !== null && node !== undefined && node !== "";
}

/**
 * The first step with a required field missing (FR-019): step 1 while a field of its list is missing from the stored
 * profile, otherwise step 2 (what is still missing then can only be there), and `undefined` once the server says the
 * profile is complete. The server's `profile_complete` decides completeness; the stored profile only tells step 1 from
 * step 2, so both paths and an old profile get the same answer.
 */
export function firstIncompleteStep(
  state: OnboardingState,
  profile: StoredProfile | undefined,
): "profile" | "preferences" | undefined {
  if (state.profile_complete) return undefined;
  if (!state.has_profile) return "profile";
  return FORM_STEP1_REQUIRED.every((pointer) => hasPointer(profile, pointer)) ? "preferences" : "profile";
}

export interface RedirectContext {
  state: OnboardingState;
  profile: StoredProfile | undefined;
  /** A back or progress link (`?edit=1`): the user is editing a finished step. */
  editing?: boolean;
}

/**
 * Where a user whose account holds `state` must actually be when they ask for `requested`. `undefined` means "stay
 * here". Derived from the session and the stored profile, never from a local flag, so a phone and a laptop agree.
 *
 * - **list** needs `profile_complete`; without it, the first incomplete step.
 * - **step 1** without `?edit=1` resumes: a complete two-step profile goes to the list, a complete form-path one to
 *   Today (onboarding is done), an incomplete one to the first incomplete step.
 * - **preferences** is reachable on both paths, except once onboarding is complete and the user is not editing: Today.
 *
 * No answer points back at the step asked for or ping-pongs: every target is a step the same state leaves alone
 * (proved over every state in onboarding-steps.test.ts).
 */
export function onboardingRedirect(requested: OnboardingStep, ctx: RedirectContext): RedirectTarget | undefined {
  const { state, profile, editing = false } = ctx;
  const incomplete = firstIncompleteStep(state, profile);
  if (requested === "list") return incomplete;
  if (editing) return undefined;
  if (requested === "preferences") return incomplete === undefined ? "today" : undefined;
  if (incomplete === undefined) return methodOfSource(state.profile_source) === undefined ? "today" : "list";
  return incomplete === "preferences" ? "preferences" : undefined;
}

/**
 * Where a user lands right after signing in, instead of Today: the first incomplete step; `undefined` means Today
 * (the profile is complete).
 */
export function signInLanding(state: OnboardingState, profile: StoredProfile | undefined): OnboardingStep | undefined {
  return firstIncompleteStep(state, profile);
}

/** The href `onboardingRedirect`'s answer corresponds to. */
export function redirectHref(locale: Locale, target: RedirectTarget): string {
  return target === "today" ? todayPath(locale) : stepPath(locale, target);
}
