"use client";

import type { ReactElement } from "react";
import { useId } from "react";

import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { CARD_HEADING, FormCard, tagMessages, tagPlaceholder } from "./form-kit";
import { parseLanguageTag } from "./language-tags";
import { LanguageTagsField } from "./language-tags-field";
import { SENIORITY_OPTIONS } from "./onboarding-options";
import { PROFILE_BOUNDS, type ProfileFormValues } from "./profile-document";

// The short form's two rows of fields (`Onboarding.dc.html`'s "Your profile" card), shared by the form method and the
// CV upload method, whose read fills the same fields.

/** Step 1's required fields left empty, by field name: shown only after the first Continue. */
export type RequiredErrors = Partial<Record<"target_titles" | "skills" | "languages", string>>;

interface FieldsProps {
  locale: Locale;
  values: ProfileFormValues;
  field: <K extends keyof ProfileFormValues>(key: K, value: ProfileFormValues[K]) => void;
  errors: RequiredErrors;
}

const GRID = "grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-4";

/** Target titles, seniority and years: the first row of `Onboarding.dc.html`'s profile card. */
export function IdentityFields({ locale, values, field, errors }: Readonly<FieldsProps>): ReactElement {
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
export function SkillFields({ locale, values, field, errors }: Readonly<FieldsProps>): ReactElement {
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

/** The profile card's line after a CV read (`Onboarding.dc.html`: a check and the sentence, accent, 14 px / 600). */
function FilledFromCv({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <p role="status" className="m-0 flex items-center gap-2 text-sm leading-normal font-semibold text-accent-text">
      <svg
        aria-hidden="true"
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        className="flex-none"
      >
        <path d="M5 12l5 5 9-10" />
      </svg>
      {t(locale, "onboarding", "profile.filledFromCv")}
    </p>
  );
}

/** The "Your profile" card: the short form's fields, and after a CV read the line that says they came from it. */
export function ProfileFieldsCard({
  filledFromCv,
  ...props
}: Readonly<FieldsProps & { filledFromCv: boolean }>): ReactElement {
  return (
    <FormCard className="flex flex-col gap-4">
      <h2 className={CARD_HEADING}>{t(props.locale, "onboarding", "profile.cardHeading")}</h2>
      {filledFromCv && <FilledFromCv locale={props.locale} />}
      <IdentityFields {...props} />
      <SkillFields {...props} />
    </FormCard>
  );
}
