"use client";

import { useRouter } from "next/navigation";
import type { ReactElement } from "react";
import { useEffect, useId, useState } from "react";

import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { TagInput } from "@/components/ui/tag-input";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useProfile, useUpdateProfile } from "@/lib/queries/me";

import { FormActions, IssueList, PrimaryButton, SecondaryButton, tagHint, tagMessages } from "./form-kit";
import { SENIORITY_OPTIONS } from "./onboarding-options";
import { stepPath } from "./onboarding-steps";
import {
  EMPTY_PROFILE_FORM,
  MAX_PASTE_CHARS,
  mergeFormProfile,
  parseProfilePaste,
  type Profile,
  PROFILE_BOUNDS,
  type ProfileFormValues,
  profileFromForm,
  type ProfileIssue,
  profileToForm,
} from "./profile-document";

type Method = "form" | "paste";

interface ProfileFormProps {
  locale: Locale;
}

interface FieldsProps {
  locale: Locale;
  values: ProfileFormValues;
  field: <K extends keyof ProfileFormValues>(key: K, value: ProfileFormValues[K]) => void;
}

/** Target titles, broad role families, seniority, years of experience — the first half of `Onboarding.dc.html`'s profile card. */
function IdentityFields({ locale, values, field }: Readonly<FieldsProps>): ReactElement {
  const seniorityId = useId();
  const tags = tagMessages(locale);

  return (
    <>
      <TagInput
        label={t(locale, "onboarding", "profile.targetTitlesLabel")}
        description={tagHint(locale, t(locale, "onboarding", "profile.targetTitlesHint"))}
        value={values.target_titles}
        onChange={(next) => {
          field("target_titles", next);
        }}
        maxItems={PROFILE_BOUNDS.target_titles.maxItems}
        maxLength={PROFILE_BOUNDS.target_titles.maxLength}
        {...tags}
      />
      <TagInput
        label={t(locale, "onboarding", "profile.roleFamiliesLabel")}
        description={tagHint(locale, t(locale, "onboarding", "profile.roleFamiliesHint"))}
        value={values.role_families}
        onChange={(next) => {
          field("role_families", next);
        }}
        maxItems={PROFILE_BOUNDS.role_families.maxItems}
        maxLength={PROFILE_BOUNDS.role_families.maxLength}
        {...tags}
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
      <Field
        label={t(locale, "onboarding", "profile.yearsLabel")}
        description={t(locale, "onboarding", "profile.yearsHint", {
          min: PROFILE_BOUNDS.years_experience.min,
          max: PROFILE_BOUNDS.years_experience.max,
        })}
      >
        <Input
          type="text"
          inputMode="numeric"
          value={values.years_experience}
          onChange={(event) => {
            field("years_experience", event.target.value);
          }}
        />
      </Field>
    </>
  );
}

/** Skills and languages — the second half of the profile card, both `TagInput`. */
function SkillFields({ locale, values, field }: Readonly<FieldsProps>): ReactElement {
  const tags = tagMessages(locale);

  return (
    <>
      <TagInput
        label={t(locale, "onboarding", "profile.skillsLabel")}
        description={tagHint(locale, t(locale, "onboarding", "profile.skillsHint"))}
        value={values.skills}
        onChange={(next) => {
          field("skills", next);
        }}
        maxItems={PROFILE_BOUNDS.skills.maxItems}
        maxLength={PROFILE_BOUNDS.skills.maxLength}
        {...tags}
      />
      <TagInput
        label={t(locale, "onboarding", "profile.languagesLabel")}
        description={tagHint(locale, t(locale, "onboarding", "profile.languagesHint"))}
        value={values.languages}
        onChange={(next) => {
          field("languages", next);
        }}
        maxItems={PROFILE_BOUNDS.languages.maxItems}
        {...tags}
      />
    </>
  );
}

function FormFields({
  locale,
  values,
  onChange,
}: Readonly<{ locale: Locale; values: ProfileFormValues; onChange: (next: ProfileFormValues) => void }>): ReactElement {
  function field<K extends keyof ProfileFormValues>(key: K, value: ProfileFormValues[K]): void {
    onChange({ ...values, [key]: value });
  }

  return (
    <div className="grid gap-5 sm:grid-cols-2">
      <IdentityFields locale={locale} values={values} field={field} />
      <SkillFields locale={locale} values={values} field={field} />
    </div>
  );
}

interface MethodPickerProps {
  locale: Locale;
  groupId: string;
  method: Method;
  onChange: (method: Method) => void;
}

/** The "fill a form" / "paste a profile" radio choice (`Onboarding.dc.html`'s method cards, minus the CV-upload card — see `ProfileForm`'s own comment). */
function MethodPicker({ locale, groupId, method, onChange }: Readonly<MethodPickerProps>): ReactElement {
  return (
    <fieldset className="flex flex-col gap-3">
      <legend id={groupId} className="text-sm font-semibold text-text">
        {t(locale, "onboarding", "profile.methodLabel")}
      </legend>
      <div className="flex flex-col gap-3 sm:flex-row">
        {(["form", "paste"] as const).map((candidate) => (
          <label
            key={candidate}
            className="flex min-h-11 flex-1 items-start gap-3 rounded-[12px] border border-border bg-surface p-4"
          >
            <input
              type="radio"
              name={groupId}
              checked={method === candidate}
              onChange={() => {
                onChange(candidate);
              }}
              className="mt-1 size-5"
            />
            <span className="flex flex-col gap-1">
              <span className="text-sm font-semibold text-text">
                {t(locale, "onboarding", candidate === "form" ? "profile.methodForm" : "profile.methodPaste")}
              </span>
              <span className="text-sm text-muted">
                {t(locale, "onboarding", candidate === "form" ? "profile.methodFormHint" : "profile.methodPasteHint")}
              </span>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}

interface PastePanelProps {
  locale: Locale;
  id: string;
  value: string;
  onChange: (next: string) => void;
}

/** The JSON-paste twin of `FormFields` (T065): a `profile.v1` document, checked client-side for convenience only. */
function PastePanel({ locale, id, value, onChange }: Readonly<PastePanelProps>): ReactElement {
  return (
    <Field
      id={id}
      label={t(locale, "onboarding", "profile.pasteLabel")}
      description={t(locale, "onboarding", "profile.pasteHint", { max: MAX_PASTE_CHARS })}
    >
      <Textarea
        id={id}
        rows={10}
        maxLength={MAX_PASTE_CHARS}
        placeholder={t(locale, "onboarding", "profile.pastePlaceholder")}
        value={value}
        onChange={(event) => {
          onChange(event.target.value);
        }}
        className="font-mono"
      />
    </Field>
  );
}

function ProfileIntro({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <h1 className="font-display text-2xl font-bold text-text">{t(locale, "onboarding", "profile.heading")}</h1>
      <p className="text-sm text-muted">{t(locale, "onboarding", "profile.lead")}</p>
      <p className="text-sm text-muted">{t(locale, "onboarding", "profile.intro")}</p>
      <p className="text-sm font-medium text-accent-text">{t(locale, "onboarding", "profile.noCvNotice")}</p>
    </div>
  );
}

/**
 * Step 1 (T065): the profile form and its JSON-paste twin, both ending
 * at the same `validateProfileDocument` so they cannot diverge. No CV
 * upload exists here — `Onboarding.dc.html` shows one as a fourth
 * method card ("Upload your CV (after v0)"), which is F12 and C-003's
 * territory, out of scope for this mission; omitted rather than built
 * disabled, so there is nothing to mistake for a working control.
 *
 * "The first profile is never blocked" (PRD F2): this component never
 * renders a cooldown or 30-day message, in either method.
 */
export function ProfileForm({ locale }: Readonly<ProfileFormProps>): ReactElement {
  const router = useRouter();
  const existing = useProfile();
  const mutation = useUpdateProfile();
  const [method, setMethod] = useState<Method>("form");
  const [values, setValues] = useState<ProfileFormValues>(EMPTY_PROFILE_FORM);
  const [paste, setPaste] = useState("");
  const [issues, setIssues] = useState<readonly ProfileIssue[]>([]);
  const [prefilled, setPrefilled] = useState(false);
  const methodGroupId = useId();
  const pasteId = useId();

  // Prefills the form from whatever the account already holds (T064's
  // "back navigation ... preserves what was entered") the first time
  // the stored profile actually arrives — not on every render, or a
  // user's own edits would be clobbered by a stale refetch.
  useEffect(() => {
    if (!prefilled && existing.data !== undefined) {
      setValues(profileToForm(existing.data));
      setPrefilled(true);
    }
  }, [existing.data, prefilled]);

  function goToPreferences(): void {
    router.push(stepPath(locale, "preferences"));
  }

  function submit(): void {
    const result = method === "paste" ? parseProfilePaste(paste) : profileFromForm(values);
    if (!result.ok) {
      setIssues(result.issues);
      return;
    }
    setIssues([]);
    const toSave: Profile = method === "paste" ? result.profile : mergeFormProfile(existing.data, result.profile);
    mutation.mutate(toSave, { onSuccess: goToPreferences });
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      className="flex flex-col gap-6"
    >
      <ProfileIntro locale={locale} />
      <MethodPicker
        locale={locale}
        groupId={methodGroupId}
        method={method}
        onChange={(next) => {
          setMethod(next);
          setIssues([]);
        }}
      />

      {method === "form" ? (
        <FormFields locale={locale} values={values} onChange={setValues} />
      ) : (
        <PastePanel locale={locale} id={pasteId} value={paste} onChange={setPaste} />
      )}

      <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={issues} />
      {mutation.isError && <p className="text-sm text-danger">{t(locale, "onboarding", "profile.submitError")}</p>}

      <FormActions>
        <PrimaryButton type="submit" disabled={mutation.isPending} data-testid="profile-submit">
          {mutation.isPending
            ? t(locale, "onboarding", "profile.submitting")
            : t(locale, "onboarding", "profile.submit")}
        </PrimaryButton>
        <SecondaryButton type="button" onClick={goToPreferences} data-testid="profile-skip">
          {t(locale, "onboarding", "profile.skip")}
        </SecondaryButton>
      </FormActions>
    </form>
  );
}
