"use client";

import type { ReactElement } from "react";
import { useEffect, useId, useState } from "react";

import {
  FormCard,
  IssueList,
  PAGE_TITLE_CLASSES,
  PrimaryButton,
  refusedFields,
  SecondaryButton,
} from "@/components/app/forms/form-kit";
import { PreferencesFields } from "@/components/app/forms/preferences-fields";
import type { Profile } from "@/components/app/forms/profile-document";
import {
  ConnectLinkCard,
  MethodPicker,
  type ProfileMethod,
  UploadLinkCard,
} from "@/components/app/forms/profile-methods";
import { actionClass, EmptyCard } from "@/components/app/list/empty-states/empty-card";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { usePreferences, useProfile, useUpdatePreferences, useUpdateProfile } from "@/lib/queries/me";

import { CARD_HEADING, CvCard } from "./profile-cv-card";
import {
  clearProfileDraft,
  emptyFormState,
  fromServerData,
  type ProfileFormState,
  readDraft,
  toPreferencesBody,
  toProfileBody,
  writeDraft,
} from "./profile-form-state";
import { ProfilePaste } from "./profile-sources";

function validate(locale: Locale, state: ProfileFormState): string | undefined {
  if (state.salaryAmount !== undefined && (!Number.isFinite(state.salaryAmount) || state.salaryAmount < 0)) {
    return t(locale, "settings", "profile.fields.minSalary.amountInvalid");
  }
  return undefined;
}

interface ProfileFormController {
  state: ProfileFormState;
  loadedFromServer: boolean;
  /** A real load failure; "nothing stored yet" (`404`) is not one, the hooks turn it into an empty document. */
  loadFailed: boolean;
  retryLoad: () => void;
  showingDraft: boolean;
  saved: boolean;
  /** The failed save's error, or `undefined`: a 422 `invalid_profile` names its refused fields (v0-29). */
  saveError: unknown;
  saving: boolean;
  salaryAmountError: string | undefined;
  handleChange: (patch: Partial<ProfileFormState>) => void;
  discardDraft: () => void;
  handleSave: () => void;
}

/**
 * Loads the server's current values, shows them before editing ("A form
 * that opens empty when data exists looks like data loss" — T093's own
 * validation checklist), keeps a local draft so a save failure never
 * loses the user's input, and saves through both `useUpdateProfile` and
 * `useUpdatePreferences` (see `profile-form-state.ts`'s module comment
 * for why both, from one piece of state). Split out of `ProfileView` so
 * neither the hook nor the render stays under this file's own
 * complexity/length limits by accident.
 */
function useProfileForm(locale: Locale): ProfileFormController {
  const profileQuery = useProfile();
  const preferencesQuery = usePreferences();
  const updateProfile = useUpdateProfile();
  const updatePreferences = useUpdatePreferences();
  const [state, setState] = useState<ProfileFormState>(emptyFormState());
  const [loadedFromServer, setLoadedFromServer] = useState(false);
  const [showingDraft, setShowingDraft] = useState(false);
  const [saved, setSaved] = useState(false);
  const [saveError, setSaveError] = useState<unknown>(undefined);

  useEffect(() => {
    if (loadedFromServer || !profileQuery.data || !preferencesQuery.data) return;
    const draft = readDraft();
    if (draft) {
      setState(draft);
      setShowingDraft(true);
    } else {
      setState(fromServerData(profileQuery.data, preferencesQuery.data));
    }
    setLoadedFromServer(true);
  }, [profileQuery.data, preferencesQuery.data, loadedFromServer]);

  function discardDraft(): void {
    if (profileQuery.data && preferencesQuery.data) {
      setState(fromServerData(profileQuery.data, preferencesQuery.data));
    }
    setShowingDraft(false);
    clearProfileDraft();
  }

  const salaryAmountError = validate(locale, state);

  function handleSave(): void {
    if (salaryAmountError) return;
    setSaveError(undefined);
    void Promise.all([
      updateProfile.mutateAsync(toProfileBody(state)),
      updatePreferences.mutateAsync(toPreferencesBody(state)),
    ])
      .then(() => {
        clearProfileDraft();
        setShowingDraft(false);
        setSaved(true);
      })
      .catch((error: unknown) => {
        setSaveError(error ?? new Error("save failed"));
      });
  }

  return {
    state,
    loadedFromServer,
    loadFailed: profileQuery.isError || preferencesQuery.isError,
    retryLoad: () => {
      if (profileQuery.isError) void profileQuery.refetch();
      if (preferencesQuery.isError) void preferencesQuery.refetch();
    },
    showingDraft,
    saved,
    saveError,
    saving: updateProfile.isPending || updatePreferences.isPending,
    salaryAmountError,
    handleChange: (patch) => {
      const next = { ...state, ...patch };
      setState(next);
      setSaved(false);
      writeDraft(next);
    },
    discardDraft,
    handleSave,
  };
}

function isFormEmpty(state: ProfileFormState): boolean {
  return (
    state.targetTitles.length === 0 &&
    state.skills.length === 0 &&
    state.languages.length === 0 &&
    !state.country &&
    state.workModes.length === 0
  );
}

function statusMessage(locale: Locale, form: ProfileFormController): string | undefined {
  if (form.saved) return t(locale, "settings", "profile.savedNotice");
  if (form.showingDraft) return t(locale, "settings", "profile.draftNotice");
  if (isFormEmpty(form.state)) return t(locale, "settings", "profile.emptyHint");
  return undefined;
}

/**
 * The status banner (`role="status"`, `accent` border, radius 10, 14 px): what the page has to say about the
 * profile right now, an unsaved draft, a save, or that nothing is saved yet. The design's own text, the CV
 * correction window "until [date]", needs a date the API does not carry, so it is not drawn. The live region stays
 * in the page when it is empty, so a message that appears is announced.
 */
function StatusBanner({
  locale,
  form,
}: {
  readonly locale: Locale;
  readonly form: ProfileFormController;
}): ReactElement {
  const message = statusMessage(locale, form);
  return (
    <div
      role="status"
      data-testid="profile-status"
      className={
        message === undefined
          ? "sr-only"
          : "flex flex-wrap items-center justify-between gap-3 rounded-[10px] border border-accent px-4 py-3.5 text-sm text-text"
      }
    >
      {message !== undefined && <span>{message}</span>}
      {message !== undefined && form.showingDraft && !form.saved && (
        <button
          type="button"
          onClick={form.discardDraft}
          className="min-h-11 font-medium text-accent-text underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text"
        >
          {t(locale, "settings", "profile.discardDraft")}
        </button>
      )}
    </div>
  );
}

/** A failed save: the refused fields when the server named them, as onboarding step 1 lists them, else "try again". */
function SaveError({ locale, error }: Readonly<{ locale: Locale; error: unknown }>): ReactElement {
  const issues = refusedFields(error);
  if (issues !== undefined) {
    return <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={issues} />;
  }
  return (
    <p role="alert" className="m-0 text-sm text-danger">
      {t(locale, "settings", "profile.errorNotice")}
    </p>
  );
}

export function ProfileView({ locale }: { readonly locale: Locale }): ReactElement {
  const form = useProfileForm(locale);
  const [method, setMethod] = useState<ProfileMethod>("form");
  const methodGroupId = useId();
  const preferences = usePreferences();

  if (!form.loadedFromServer) {
    return (
      <>
        <h1 className={PAGE_TITLE_CLASSES}>{t(locale, "onboarding", "profilePage.title")}</h1>
        {form.loadFailed && (
          <EmptyCard
            role="alert"
            title={t(locale, "settings", "profile.loadError.heading")}
            body={t(locale, "settings", "profile.loadError.body")}
            actions={
              <button type="button" onClick={form.retryLoad} className={actionClass(false)}>
                {t(locale, "settings", "profile.loadError.retry")}
              </button>
            }
          />
        )}
      </>
    );
  }

  function loadPasted(profile: Profile): void {
    form.handleChange(fromServerData(profile, preferences.data ?? {}));
    setMethod("form");
  }

  return (
    <>
      <h1 className={PAGE_TITLE_CLASSES}>{t(locale, "onboarding", "profilePage.title")}</h1>
      <StatusBanner locale={locale} form={form} />
      {/* v0-31 (maintainer): onboarding step 1's method tabs, the same component, and one card for the chosen one. */}
      <MethodPicker locale={locale} groupId={methodGroupId} method={method} onChange={setMethod} uploadEnabled />
      {method === "form" && <CvCard locale={locale} state={form.state} onChange={form.handleChange} />}
      {method === "paste" && <ProfilePaste locale={locale} onApply={loadPasted} />}
      {method === "connect" && <ConnectLinkCard locale={locale} />}
      {method === "upload" && <UploadLinkCard locale={locale} />}
      {/* Onboarding step 2's fields and wording; its title and lead head the card. */}
      <FormCard className="flex flex-col gap-4">
        <h2 className={CARD_HEADING}>{t(locale, "onboarding", "preferences.heading")}</h2>
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{t(locale, "onboarding", "preferences.lead")}</p>
        <PreferencesFields
          locale={locale}
          state={form.state}
          onChange={form.handleChange}
          salaryError={form.salaryAmountError}
        />
      </FormCard>
      {form.saveError !== undefined && <SaveError locale={locale} error={form.saveError} />}
      <div className="flex gap-3">
        <PrimaryButton type="button" disabled={form.saving} onClick={form.handleSave}>
          {t(locale, "onboarding", "profilePage.save")}
        </PrimaryButton>
        <SecondaryButton type="button" disabled={form.saving} onClick={form.discardDraft}>
          {t(locale, "onboarding", "profilePage.cancel")}
        </SecondaryButton>
      </div>
    </>
  );
}
