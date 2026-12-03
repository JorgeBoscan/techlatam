"use client";

import type { ReactElement } from "react";
import { useEffect, useState } from "react";

import {
  EmploymentTypeFields,
  LeadershipFields,
  LocationFields,
  MinSalaryFields,
  WorkModesFields,
} from "@/components/app/account/profile-preferences-fields";
import { LanguagesEditor, SkillsEditor } from "@/components/app/account/profile-skills-languages";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { usePreferences, useProfile, useUpdatePreferences, useUpdateProfile } from "@/lib/queries/me";

import {
  clearDraft,
  emptyFormState,
  fromServerData,
  type ProfileFormState,
  readDraft,
  toPreferencesBody,
  toProfileBody,
  writeDraft,
} from "./profile-form-state";

const SENIORITY_OPTIONS = ["junior", "mid", "senior", "lead", "staff", "principal"] as const;

function tagInputMessages(locale: Locale, field: "targetTitles" | "domains" | "excludeKeywords") {
  return {
    removeLabel: (value: string) => t(locale, "settings", `profile.fields.${field}.remove`, { value }),
    duplicateMessage: (value: string) => t(locale, "settings", `profile.fields.${field}.duplicate`, { value }),
    capMessage: (max: number) => t(locale, "settings", `profile.fields.${field}.cap`, { max }),
    lengthMessage: (max: number) => t(locale, "settings", `profile.fields.${field}.length`, { max }),
  };
}

/** Target titles, seniority, years of experience, skills, languages, domains, leadership — the `profile.v1`-backed half (T093). */
function ProfileSection({
  locale,
  state,
  onChange,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
}): ReactElement {
  return (
    <section className="flex flex-col gap-5 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-xl font-bold text-text">
        {t(locale, "settings", "profile.sections.profile.heading")}
      </h2>
      <TagInput
        label={t(locale, "settings", "profile.fields.targetTitles.label")}
        description={t(locale, "settings", "profile.fields.targetTitles.description")}
        value={state.targetTitles}
        onChange={(next) => {
          onChange({ targetTitles: next });
        }}
        {...tagInputMessages(locale, "targetTitles")}
      />
      <div className="flex flex-wrap gap-4">
        <Field label={t(locale, "settings", "profile.fields.seniority.label")} className="min-w-[160px]">
          <Select
            value={state.seniority}
            onChange={(event) => {
              onChange({ seniority: event.target.value });
            }}
          >
            <option value="" />
            {SENIORITY_OPTIONS.map((option) => (
              <option key={option} value={option}>
                {t(locale, "settings", `profile.fields.seniority.options.${option}`)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t(locale, "settings", "profile.fields.yearsExperience.label")} className="w-32">
          <Input
            type="number"
            min={0}
            value={state.yearsExperience ?? ""}
            onChange={(event) => {
              onChange({ yearsExperience: event.target.value === "" ? undefined : Number(event.target.value) });
            }}
          />
        </Field>
      </div>
      <SkillsEditor
        locale={locale}
        value={state.skills}
        onChange={(skills) => {
          onChange({ skills });
        }}
      />
      <LanguagesEditor
        locale={locale}
        value={state.languages}
        onChange={(languages) => {
          onChange({ languages });
        }}
      />
      <TagInput
        label={t(locale, "settings", "profile.fields.domains.label")}
        description={t(locale, "settings", "profile.fields.domains.description")}
        value={state.domains}
        onChange={(next) => {
          onChange({ domains: next });
        }}
        {...tagInputMessages(locale, "domains")}
      />
      <LeadershipFields locale={locale} state={state} onChange={onChange} />
      {/*
       * A future cooldown message (PRD F2: the CV part is editable only
       * once every 30 days, with a 24-hour correction window) has no
       * data to show yet — this mission builds no CV upload, so there is
       * no CV part of the profile to be on cooldown. This comment marks
       * where that message renders once the CV part exists; nothing
       * above disables editing, and nothing should until that part is
       * built.
       */}
    </section>
  );
}

/** Country, work modes, employment types, minimum salary, excluded keywords — always editable, never blocked (PRD F2). */
function PreferencesSection({
  locale,
  state,
  onChange,
  salaryAmountError,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
  readonly salaryAmountError: string | undefined;
}): ReactElement {
  return (
    <section className="flex flex-col gap-5 rounded-[18px] border border-border bg-surface p-6">
      <div className="flex flex-col gap-1">
        <h2 className="font-display text-xl font-bold text-text">
          {t(locale, "settings", "profile.sections.preferences.heading")}
        </h2>
        <p className="text-sm text-muted">{t(locale, "settings", "profile.sections.preferences.hint")}</p>
      </div>
      <LocationFields locale={locale} state={state} onChange={onChange} />
      <WorkModesFields locale={locale} state={state} onChange={onChange} />
      <EmploymentTypeFields locale={locale} state={state} onChange={onChange} />
      <MinSalaryFields locale={locale} state={state} onChange={onChange} amountError={salaryAmountError} />
      <TagInput
        label={t(locale, "settings", "profile.fields.excludeKeywords.label")}
        description={t(locale, "settings", "profile.fields.excludeKeywords.description")}
        value={state.excludeKeywords}
        onChange={(next) => {
          onChange({ excludeKeywords: next });
        }}
        {...tagInputMessages(locale, "excludeKeywords")}
      />
    </section>
  );
}

function validate(locale: Locale, state: ProfileFormState): string | undefined {
  if (state.salaryAmount !== undefined && (!Number.isFinite(state.salaryAmount) || state.salaryAmount < 0)) {
    return t(locale, "settings", "profile.fields.minSalary.amountInvalid");
  }
  return undefined;
}

interface ProfileFormController {
  state: ProfileFormState;
  loadedFromServer: boolean;
  showingDraft: boolean;
  saved: boolean;
  saveError: boolean;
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
  const [saveError, setSaveError] = useState(false);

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
    clearDraft();
  }

  const salaryAmountError = validate(locale, state);

  function handleSave(): void {
    if (salaryAmountError) return;
    setSaveError(false);
    void Promise.all([
      updateProfile.mutateAsync(toProfileBody(state)),
      updatePreferences.mutateAsync(toPreferencesBody(state)),
    ])
      .then(() => {
        clearDraft();
        setShowingDraft(false);
        setSaved(true);
      })
      .catch(() => {
        setSaveError(true);
      });
  }

  return {
    state,
    loadedFromServer,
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

/** Draft banner, save/validation notices, and the Save/Cancel buttons — T093. */
function ProfileFormFooter({
  locale,
  form,
}: {
  readonly locale: Locale;
  readonly form: ProfileFormController;
}): ReactElement {
  return (
    <>
      {form.showingDraft && (
        <div
          role="status"
          className="flex items-center justify-between gap-3 rounded-[8px] border border-border bg-panel p-3 text-sm text-text"
        >
          <span>{t(locale, "settings", "profile.draftNotice")}</span>
          <button type="button" onClick={form.discardDraft} className="font-medium text-accent-text">
            {t(locale, "settings", "profile.discardDraft")}
          </button>
        </div>
      )}
      {form.saveError && (
        <p role="alert" className="text-sm text-danger">
          {t(locale, "settings", "profile.errorNotice")}
        </p>
      )}
      {form.saved && (
        <p role="status" className="text-sm text-accent-text">
          {t(locale, "settings", "profile.savedNotice")}
        </p>
      )}
      <div className="flex gap-3">
        <button
          type="button"
          disabled={form.saving}
          onClick={form.handleSave}
          className="inline-flex min-h-11 items-center justify-center rounded-[8px] bg-accent px-5 text-sm font-semibold text-on-accent disabled:opacity-60"
        >
          {t(locale, "settings", "profile.saveButton")}
        </button>
        <button
          type="button"
          disabled={form.saving}
          onClick={form.discardDraft}
          className="inline-flex min-h-11 items-center justify-center rounded-[8px] border border-border px-5 text-sm font-semibold text-text"
        >
          {t(locale, "settings", "profile.cancelButton")}
        </button>
      </div>
    </>
  );
}

export function ProfileView({ locale }: { readonly locale: Locale }): ReactElement {
  const form = useProfileForm(locale);

  if (!form.loadedFromServer) {
    return <h1 className="font-display text-3xl font-bold text-text">{t(locale, "settings", "profile.title")}</h1>;
  }

  return (
    <>
      <h1 className="font-display text-3xl font-bold text-text">{t(locale, "settings", "profile.title")}</h1>
      {isFormEmpty(form.state) && <p className="text-sm text-muted">{t(locale, "settings", "profile.emptyHint")}</p>}
      <ProfileSection locale={locale} state={form.state} onChange={form.handleChange} />
      <PreferencesSection
        locale={locale}
        state={form.state}
        onChange={form.handleChange}
        salaryAmountError={form.salaryAmountError}
      />
      <ProfileFormFooter locale={locale} form={form} />
    </>
  );
}
