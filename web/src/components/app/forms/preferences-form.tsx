"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import type { ReactElement } from "react";
import { useEffect, useState } from "react";

import {
  emptyProfile,
  fromServerData,
  withPreferenceFields,
  withPreferenceHalf,
} from "@/app/[locale]/(app)/profile/profile-form-state";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { keys } from "@/lib/queries/keys";
import { usePreferences, useProfile, useSession, useUpdatePreferences, useUpdateProfile } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { ButtonLink, FormCard, PrimaryButton, StepActions, StepIntro, SubmitError } from "./form-kit";
import { useAnnounceOnboardingNavigation } from "./onboarding-shell";
import { stepPath, todayPath } from "./onboarding-steps";
import { PreferencesFields, type PreferencesFieldsState } from "./preferences-fields";
import { PREFERENCE_BOUNDS } from "./profile-document";

type Profile = components["schemas"]["profile.v1"];
type Preferences = components["schemas"]["Preferences"];

/** The amount is optional; when it is there it must be a number inside the contract's bounds. */
function salaryProblem(locale: Locale, amount: number | undefined): string | undefined {
  if (amount === undefined) return undefined;
  const { min, max } = PREFERENCE_BOUNDS.min_salary;
  if (!Number.isFinite(amount) || amount < min || amount > max) {
    return t(locale, "onboarding", "preferences.salaryRange", { min, max });
  }
  return undefined;
}

/** What the account already holds, as the step's fields: `profile.v1` first, `Preferences` filling what it left blank. */
function pick(state: ReturnType<typeof fromServerData>): PreferencesFieldsState {
  return {
    country: state.country,
    city: state.city,
    workModes: state.workModes,
    employmentTypes: state.employmentTypes,
    salaryAmount: state.salaryAmount,
    salaryCurrency: state.salaryCurrency,
    salaryPeriod: state.salaryPeriod,
    salaryBasis: state.salaryBasis,
    excludeKeywords: state.excludeKeywords,
    includeNoSalary: state.includeNoSalary,
  };
}

/**
 * The step's fields: blank until the account's two documents arrive, then what they hold (once). A field the user
 * changed before they arrived keeps the user's value, so a country picked early is not wiped by the prefill.
 */
function usePrefilledState(
  profile: Profile | undefined,
  preferences: Preferences | undefined,
): [PreferencesFieldsState, (patch: Partial<PreferencesFieldsState>) => void] {
  const [state, setState] = useState<PreferencesFieldsState>(() => pick(fromServerData(emptyProfile(), {})));
  const [edited, setEdited] = useState<Partial<PreferencesFieldsState>>({});
  const [prefilled, setPrefilled] = useState(false);
  useEffect(() => {
    if (!prefilled && profile !== undefined && preferences !== undefined) {
      setState({ ...pick(fromServerData(profile, preferences)), ...edited });
      setPrefilled(true);
    }
  }, [profile, preferences, prefilled, edited]);
  function update(patch: Partial<PreferencesFieldsState>): void {
    setState((current) => ({ ...current, ...patch }));
    if (!prefilled) setEdited((current) => ({ ...current, ...patch }));
  }
  return [state, update];
}

/** The profile document is written only when the account has one or the step collected a field only it can hold. */
function needsProfile(hasProfile: boolean, state: PreferencesFieldsState): boolean {
  return (
    hasProfile ||
    state.city !== "" ||
    state.employmentTypes.length > 0 ||
    state.salaryPeriod !== "month" ||
    state.salaryBasis !== "gross"
  );
}

/**
 * Step 2 (T066, `OnboardingPrefs.dc.html`): country and city, work modes, employment types, the minimum salary
 * row and the exclusions. "Preference changes are never blocked" (PRD F2): there is no cooldown path here.
 * `Preferences` holds what it can; the city, employment types and the salary's period and basis live in
 * `profile.v1`'s preference half, which is written too when the account has a profile or one of those is set.
 */
export function PreferencesForm({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  const router = useRouter();
  const queryClient = useQueryClient();
  const announceNavigation = useAnnounceOnboardingNavigation();
  const session = useSession();
  const profile = useProfile();
  const preferences = usePreferences();
  const updateProfile = useUpdateProfile();
  const updatePreferences = useUpdatePreferences();
  const [state, update] = usePrefilledState(profile.data, preferences.data);
  const [failed, setFailed] = useState(false);
  const salaryError = salaryProblem(locale, state.salaryAmount);
  // The country is required (maintainer, 2026-12-09); its message waits for the first submit, so an untouched form
  // opens without an error.
  const [submitted, setSubmitted] = useState(false);
  const countryError =
    submitted && state.country === "" ? t(locale, "onboarding", "preferences.countryRequired") : undefined;

  async function save(): Promise<void> {
    setFailed(false);
    try {
      if (needsProfile(session.data?.onboarding.has_profile ?? false, state)) {
        await updateProfile.mutateAsync(withPreferenceHalf(profile.data ?? emptyProfile(), state));
      }
      await updatePreferences.mutateAsync(withPreferenceFields(preferences.data ?? {}, state));
    } catch {
      setFailed(true);
      return;
    }
    // The guard reads the step being left until the push lands; announcing "list" first, then waiting for a fresh
    // session, keeps it from sending a user who now holds both halves to Today (review cycles 2 and 6).
    announceNavigation("list");
    await queryClient.invalidateQueries({ queryKey: keys.me.session() });
    router.push(stepPath(locale, "list"));
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        setSubmitted(true);
        if (salaryError === undefined && state.country !== "") void save();
      }}
      className="flex flex-col gap-6"
    >
      <StepIntro
        title={t(locale, "onboarding", "preferences.heading")}
        lead={t(locale, "onboarding", "preferences.lead")}
      />
      <FormCard>
        <PreferencesFields
          locale={locale}
          variant="onboarding"
          state={state}
          onChange={update}
          salaryError={salaryError}
          countryError={countryError}
        />
      </FormCard>

      {failed && <SubmitError>{t(locale, "onboarding", "preferences.submitError")}</SubmitError>}

      <StepActions
        back={
          <ButtonLink tone="secondary" href={stepPath(locale, "profile", true)} data-testid="preferences-back">
            {t(locale, "onboarding", "preferences.back")}
          </ButtonLink>
        }
      >
        <ButtonLink tone="secondary" href={todayPath(locale)} data-testid="preferences-skip">
          {t(locale, "onboarding", "preferences.skip")}
        </ButtonLink>
        <PrimaryButton
          type="submit"
          disabled={updateProfile.isPending || updatePreferences.isPending}
          data-testid="preferences-submit"
        >
          {updateProfile.isPending || updatePreferences.isPending
            ? t(locale, "onboarding", "preferences.submitting")
            : t(locale, "onboarding", "preferences.submit")}
        </PrimaryButton>
      </StepActions>
    </form>
  );
}
