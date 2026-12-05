"use client";

import type { ReactElement } from "react";

import { LeadershipFields } from "@/components/app/account/profile-preferences-fields";
import { SkillsGrid } from "@/components/app/account/profile-skills-languages";
import { FormCard, tagMessages, tagPlaceholder } from "@/components/app/forms/form-kit";
import { LanguageTagsField } from "@/components/app/forms/language-tags-field";
import { SENIORITY_OPTIONS } from "@/components/app/forms/onboarding-options";
import { PROFILE_BOUNDS } from "@/components/app/forms/profile-document";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { ProfileFormState } from "./profile-form-state";

export const TITLES_ID = "profile-titles";
export const CARD_HEADING = "m-0 font-display text-xl font-bold leading-[1.2] tracking-[-0.01em] text-text";

interface CardProps {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
}

/** Target titles, seniority and years: a 3:1:1 wrap row (`flex: 3 1 340px`, `1 1 160px`, `1 1 160px`). */
function IdentityRow({ locale, state, onChange }: Readonly<CardProps>): ReactElement {
  return (
    <div className="flex flex-wrap gap-4">
      <div className="min-w-0 flex-[3_1_340px]">
        <TagInput
          id={TITLES_ID}
          label={t(locale, "onboarding", "profilePage.titlesLabel")}
          description={t(locale, "onboarding", "profilePage.titlesHint")}
          placeholder={tagPlaceholder(locale)}
          value={state.targetTitles}
          onChange={(next) => {
            onChange({ targetTitles: next });
          }}
          maxItems={PROFILE_BOUNDS.target_titles.maxItems}
          maxLength={PROFILE_BOUNDS.target_titles.maxLength}
          {...tagMessages(locale)}
        />
      </div>
      <div className="min-w-0 flex-[1_1_160px]">
        <Field label={t(locale, "onboarding", "profilePage.seniorityLabel")}>
          <Select
            value={state.seniority}
            onChange={(event) => {
              onChange({ seniority: event.target.value });
            }}
          >
            <option value="" />
            {SENIORITY_OPTIONS.map((option) => (
              <option key={option} value={option}>
                {t(locale, "onboarding", `seniorityOptions.${option}`)}
              </option>
            ))}
          </Select>
        </Field>
      </div>
      <div className="min-w-0 flex-[1_1_160px]">
        <Field label={t(locale, "onboarding", "profilePage.yearsLabel")}>
          <Input
            type="text"
            inputMode="numeric"
            value={state.yearsExperience ?? ""}
            onChange={(event) => {
              const digits = event.target.value.replace(/\D/g, "");
              onChange({ yearsExperience: digits === "" ? undefined : Number(digits) });
            }}
          />
        </Field>
      </div>
    </div>
  );
}

/** Languages, domains and leadership: the card's last row, three columns that wrap. */
function ClosingRow({ locale, state, onChange }: Readonly<CardProps>): ReactElement {
  return (
    <div className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-4">
      <LanguageTagsField
        locale={locale}
        label={t(locale, "onboarding", "profilePage.languagesLabel")}
        description={t(locale, "onboarding", "profilePage.languagesHint")}
        placeholder={tagPlaceholder(locale)}
        value={state.languages}
        onChange={(languages) => {
          onChange({ languages });
        }}
      />
      <TagInput
        label={t(locale, "onboarding", "profilePage.domainsLabel")}
        description={t(locale, "onboarding", "profilePage.domainsHint")}
        placeholder={tagPlaceholder(locale)}
        value={state.domains}
        onChange={(next) => {
          onChange({ domains: next });
        }}
        maxItems={PROFILE_BOUNDS.domains.maxItems}
        maxLength={PROFILE_BOUNDS.domains.maxLength}
        {...tagMessages(locale)}
      />
      <LeadershipFields locale={locale} state={state} onChange={onChange} />
    </div>
  );
}

/** "From your CV": the profile's CV half. The cooldown line under the title needs data the API does not carry yet. */
export function CvCard({ locale, state, onChange }: Readonly<CardProps>): ReactElement {
  return (
    <FormCard className="flex flex-col gap-4">
      <h2 className={CARD_HEADING}>{t(locale, "onboarding", "profilePage.cvHeading")}</h2>
      <IdentityRow locale={locale} state={state} onChange={onChange} />
      <SkillsGrid
        locale={locale}
        value={state.skills}
        onChange={(skills) => {
          onChange({ skills });
        }}
      />
      <ClosingRow locale={locale} state={state} onChange={onChange} />
    </FormCard>
  );
}
