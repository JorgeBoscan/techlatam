"use client";

import type { UseQueryResult } from "@tanstack/react-query";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { Dispatch, ReactElement, SetStateAction } from "react";
import { useEffect, useId, useState } from "react";

import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { usePreferences, useProfile, useSession, useUpdateProfile } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { ConnectPanel } from "./connect-panel";
import {
  CARD_HEADING,
  FormCard,
  IssueList,
  PrimaryButton,
  refusedFields,
  StepActions,
  StepIntro,
  SubmitError,
  tagMessages,
  tagPlaceholder,
  useFocusOnRefusal,
} from "./form-kit";
import { parseLanguageTag } from "./language-tags";
import { LanguageTagsField } from "./language-tags-field";
import { SENIORITY_OPTIONS } from "./onboarding-options";
import { useAnnounceOnboardingNavigation } from "./onboarding-shell";
import { stepPath } from "./onboarding-steps";
import {
  EMPTY_PROFILE_FORM,
  mergeFormProfile,
  parseProfilePaste,
  type Profile,
  PROFILE_BOUNDS,
  type ProfileFormValues,
  profileFromForm,
  type ProfileIssue,
  profileToForm,
  type ProfileValidation,
  requireCompleteProfile,
} from "./profile-document";
import { MethodPicker, parseMethod, PastePanel, type ProfileMethod } from "./profile-methods";
import { FORM_STEP1_REQUIRED, missingPointers, storedProfile } from "./required-profile";

type Preferences = components["schemas"]["Preferences"];

interface ProfileFormProps {
  locale: Locale;
}

/** Step 1's required fields left empty, by field name: shown only after the first Continue. */
type RequiredErrors = Partial<Record<"target_titles" | "skills" | "languages", string>>;

interface FieldsProps {
  locale: Locale;
  values: ProfileFormValues;
  field: <K extends keyof ProfileFormValues>(key: K, value: ProfileFormValues[K]) => void;
  errors: RequiredErrors;
}

const GRID = "grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-4";

/** Target titles, seniority and years: the first row of `Onboarding.dc.html`'s profile card. */
function IdentityFields({ locale, values, field, errors }: Readonly<FieldsProps>): ReactElement {
  const seniorityId = useId();

  return (
    <div className={GRID}>
      <TagInput
        label={t(locale, "onboarding", "profile.targetTitlesLabel")}
        description={t(locale, "onboarding", "profile.targetTitlesHint")}
        error={errors.target_titles}
        placeholder={tagPlaceholder(locale)}
        value={values.target_titles}
        onChange={(next) => {
          field("target_titles", next);
        }}
        maxItems={PROFILE_BOUNDS.target_titles.maxItems}
        maxLength={PROFILE_BOUNDS.target_titles.maxLength}
        {...tagMessages(locale)}
      />
      <Field label={t(locale, "onboarding", "profile.seniorityLabel")} id={seniorityId}>
        <Select
          id={seniorityId}
          value={values.seniority}
          onChange={(event) => {
            field("seniority", event.target.value);
          }}
        >
          <option value="">{t(locale, "onboarding", "profile.seniorityPlaceholder")}</option>
          {SENIORITY_OPTIONS.map((option) => (
            <option key={option} value={option}>
              {t(locale, "onboarding", `seniorityOptions.${option}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t(locale, "onboarding", "profile.yearsLabel")}>
        <Input
          type="text"
          inputMode="numeric"
          value={values.years_experience}
          onChange={(event) => {
            field("years_experience", event.target.value);
          }}
        />
      </Field>
    </div>
  );
}

/** Skills and languages, the second row of the card. Languages are held as `code:level` and drawn as tags. */
function SkillFields({ locale, values, field, errors }: Readonly<FieldsProps>): ReactElement {
  const entries = values.languages.flatMap((tag) => parseLanguageTag(tag) ?? []);

  return (
    <div className={GRID}>
      <TagInput
        label={t(locale, "onboarding", "profile.skillsLabel")}
        description={t(locale, "onboarding", "profile.skillsHint")}
        error={errors.skills}
        placeholder={tagPlaceholder(locale)}
        value={values.skills}
        onChange={(next) => {
          field("skills", next);
        }}
        maxItems={PROFILE_BOUNDS.skills.maxItems}
        maxLength={PROFILE_BOUNDS.skills.maxLength}
        {...tagMessages(locale)}
      />
      <LanguageTagsField
        locale={locale}
        label={t(locale, "onboarding", "profile.languagesLabel")}
        description={t(locale, "onboarding", "profile.languagesHint")}
        error={errors.languages}
        value={entries}
        onChange={(next) => {
          field(
            "languages",
            next.map((entry) => `${entry.code}:${entry.level}`),
          );
        }}
      />
    </div>
  );
}

/**
 * Step 1 (T065): the method cards, then the profile form or its JSON-paste twin, both ending at the same
 * `validateProfileDocument` so they cannot diverge. The CV upload card is drawn disabled (F12, after v0): no CV
 * is ever read here, and no field of this form can hold CV text or contact details.
 *
 * "The first profile is never blocked" (PRD F2): this component never renders a cooldown or 30-day message. Since
 * v0-36 Continue also needs the required set (FR-018): per field in the short form, after the overlay in the paste,
 * and by asking the server for a connected assistant's profile. There is no "Skip for now".
 */
/**
 * A failed save. A 422 `invalid_profile` names the refused fields in the same list the paste's own check uses; any
 * other failure keeps the generic "try again".
 */
function SaveError({ locale, error }: Readonly<{ locale: Locale; error: Error | null }>): ReactElement | null {
  if (error === null) return null;
  const issues = refusedFields(error);
  if (issues !== undefined) {
    return <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={issues} />;
  }
  return <SubmitError>{t(locale, "onboarding", "profile.submitError")}</SubmitError>;
}

/** The chosen method lives in the URL (`?method=`), written with `replace` so it adds no history entry. */
function useUrlMethod(): [ProfileMethod, (next: ProfileMethod) => void] {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const [method, setMethod] = useState<ProfileMethod>(() => parseMethod(searchParams.get("method")));
  function choose(next: ProfileMethod): void {
    setMethod(next);
    const params = new URLSearchParams(searchParams.toString());
    params.set("method", next);
    router.replace(`${pathname}?${params.toString()}`);
  }
  return [method, choose];
}

/**
 * Asks the server whether the account's profile is complete (a connected assistant's `set_profile`, or a paste just
 * saved): complete goes on to the list step, incomplete calls `onIncomplete`, a failed fetch is `failed`.
 */
function useContinueWhenComplete(
  locale: Locale,
  onIncomplete: () => void,
): {
  run: () => Promise<void>;
  failed: boolean;
  reset: () => void;
} {
  const router = useRouter();
  const session = useSession();
  const announce = useAnnounceOnboardingNavigation();
  const [failed, setFailed] = useState(false);
  async function run(): Promise<void> {
    setFailed(false);
    const result = await session.refetch();
    if (result.isError || result.data === undefined) {
      setFailed(true);
    } else if (result.data.onboarding.profile_complete) {
      announce("list");
      router.push(stepPath(locale, "list"));
    } else {
      onIncomplete();
    }
  }
  return {
    run,
    failed,
    reset: () => {
      setFailed(false);
    },
  };
}

/** The short form's required fields (`FORM_STEP1_REQUIRED`) that are empty, each with its message. */
function requiredErrors(locale: Locale, values: ProfileFormValues): RequiredErrors {
  const missing = missingPointers(values, FORM_STEP1_REQUIRED);
  return {
    ...(missing.includes("/target_titles") && {
      target_titles: t(locale, "onboarding", "profile.required.target_titles"),
    }),
    ...(missing.includes("/skills") && { skills: t(locale, "onboarding", "profile.required.skills") }),
    ...(missing.includes("/languages") && { languages: t(locale, "onboarding", "profile.required.languages") }),
  };
}

/**
 * Prefills the form from whatever the account already holds (T064's "back navigation ... preserves what was entered")
 * the first time the stored profile actually arrives, not on every render, or a user's own edits would be clobbered
 * by a stale refetch.
 */
function usePrefilledValues(
  stored: Profile | undefined,
): [ProfileFormValues, Dispatch<SetStateAction<ProfileFormValues>>] {
  const [values, setValues] = useState<ProfileFormValues>(EMPTY_PROFILE_FORM);
  const [prefilled, setPrefilled] = useState(false);
  useEffect(() => {
    if (!prefilled && stored !== undefined) {
      setValues(profileToForm(stored));
      setPrefilled(true);
    }
  }, [stored, prefilled]);
  return [values, setValues];
}

/**
 * The paste, parsed and then checked against the required set after the overlay on the stored profile. Until the
 * account's own documents have loaded the server's 422 decides instead.
 */
function checkedPaste(
  paste: string,
  existing: UseQueryResult<Profile>,
  preferences: UseQueryResult<Preferences>,
): ProfileValidation {
  const parsed = parseProfilePaste(paste);
  if (!existing.isSuccess || !preferences.isSuccess) return parsed;
  return requireCompleteProfile(parsed, storedProfile(existing.data, preferences.data));
}

function useProfileFormState(locale: Locale) {
  const router = useRouter();
  const existing = useProfile();
  const preferences = usePreferences();
  const formSave = useUpdateProfile({ source: "form" });
  const pasteSave = useUpdateProfile({ source: "paste" });
  const [method, chooseMethod] = useUrlMethod();
  const [values, setValues] = usePrefilledValues(existing.data);
  const [paste, setPaste] = useState("");
  const [issues, setIssues] = useState<readonly ProfileIssue[]>([]);
  const [submitted, setSubmitted] = useState(false);
  const [notComplete, setNotComplete] = useState(false);
  const { formRef, refuse } = useFocusOnRefusal();
  const check = useContinueWhenComplete(locale, () => {
    setNotComplete(true);
    refuse();
  });
  const errors = submitted && method === "form" ? requiredErrors(locale, values) : {};
  const mutation = method === "paste" ? pasteSave : formSave;

  function savePaste(): void {
    const result = checkedPaste(paste, existing, preferences);
    if (!result.ok) {
      setIssues(result.issues);
      refuse();
      return;
    }
    setIssues([]);
    pasteSave.mutate(result.profile, {
      onSuccess: () => {
        void check.run();
      },
    });
  }

  function saveForm(): void {
    const result = profileFromForm(values);
    if (!result.ok || Object.keys(requiredErrors(locale, values)).length > 0) {
      setIssues(result.ok ? [] : result.issues);
      setSubmitted(true);
      refuse();
      return;
    }
    setIssues([]);
    formSave.mutate(mergeFormProfile(existing.data, result.profile), {
      onSuccess: () => {
        router.push(stepPath(locale, "preferences"));
      },
    });
  }

  function submit(): void {
    setNotComplete(false);
    if (method === "paste") savePaste();
    else if (method === "form") saveForm();
    else void check.run();
  }

  function choose(next: ProfileMethod): void {
    chooseMethod(next);
    setIssues([]);
    setSubmitted(false);
    setNotComplete(false);
    check.reset();
  }

  return {
    method,
    choose,
    values,
    errors,
    paste,
    setPaste,
    issues,
    notComplete,
    sessionFailed: check.failed,
    mutation,
    formRef,
    submit,
    setValues,
  };
}

export function ProfileForm({ locale }: Readonly<ProfileFormProps>): ReactElement {
  const state = useProfileFormState(locale);
  const methodGroupId = useId();
  const pasteId = useId();
  const { method, mutation } = state;
  function field<K extends keyof ProfileFormValues>(key: K, value: ProfileFormValues[K]): void {
    state.setValues((current) => ({ ...current, [key]: value }));
  }

  return (
    <form
      ref={state.formRef}
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        state.submit();
      }}
      className="flex flex-col gap-6"
    >
      <StepIntro title={t(locale, "onboarding", "profile.heading")} lead={t(locale, "onboarding", "profile.lead")} />
      <MethodPicker locale={locale} groupId={methodGroupId} method={method} onChange={state.choose} />

      {method === "form" && (
        <FormCard className="flex flex-col gap-4">
          <h2 className={CARD_HEADING}>{t(locale, "onboarding", "profile.cardHeading")}</h2>
          <IdentityFields locale={locale} values={state.values} field={field} errors={state.errors} />
          <SkillFields locale={locale} values={state.values} field={field} errors={state.errors} />
        </FormCard>
      )}
      {method === "paste" && <PastePanel locale={locale} id={pasteId} value={state.paste} onChange={state.setPaste} />}
      {method === "connect" && (
        <ConnectPanel
          locale={locale}
          error={state.notComplete ? t(locale, "onboarding", "profile.connectIncomplete") : undefined}
        />
      )}

      <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={state.issues} />
      <SaveError locale={locale} error={mutation.error} />
      {(state.sessionFailed || (state.notComplete && method === "paste")) && (
        <SubmitError>{t(locale, "onboarding", "profile.submitError")}</SubmitError>
      )}

      <StepActions>
        <PrimaryButton type="submit" disabled={mutation.isPending} data-testid="profile-submit">
          {mutation.isPending
            ? t(locale, "onboarding", "profile.submitting")
            : t(locale, "onboarding", "profile.submit")}
        </PrimaryButton>
      </StepActions>
    </form>
  );
}
