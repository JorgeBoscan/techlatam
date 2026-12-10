"use client";

import type { ReactElement } from "react";
import { useEffect, useId, useState } from "react";

import type { ProfileFormState } from "@/app/[locale]/(app)/profile/profile-form-state";
import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { useIsPhone } from "@/components/app/list/use-is-phone";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { EMPLOYMENT_TYPES } from "@/lib/job-taxonomy";

import { tagMessages } from "./form-kit";
import {
  BASIS_OPTIONS,
  countryOptions,
  CURRENCY_OPTIONS,
  PERIOD_OPTIONS,
  WORK_MODE_LABEL_KEYS,
  WORK_MODE_OPTIONS,
} from "./onboarding-options";
import { PREFERENCE_BOUNDS } from "./profile-document";

/** The preference half of the profile form: what Step 2 and the Profile page's Preferences card both edit. */
export type PreferencesFieldsState = Pick<
  ProfileFormState,
  | "country"
  | "city"
  | "workModes"
  | "employmentTypes"
  | "salaryAmount"
  | "salaryCurrency"
  | "salaryPeriod"
  | "salaryBasis"
  | "excludeKeywords"
  | "includeNoSalary"
>;

interface PreferencesFieldsProps {
  locale: Locale;
  state: PreferencesFieldsState;
  onChange: (patch: Partial<PreferencesFieldsState>) => void;
  salaryError?: string | undefined;
  countryError?: string | undefined;
  /** "Choose at least one work mode": under the Work modes group, which carries `aria-invalid` (no outline). */
  workModesError?: string | undefined;
}

const GRID = "grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-4";

function without<T>(list: readonly T[], value: T): T[] {
  return list.filter((item) => item !== value);
}

function LocationRow({ locale, state, onChange, countryError }: Readonly<PreferencesFieldsProps>): ReactElement {
  return (
    <div className={GRID}>
      <Field label={t(locale, "onboarding", "preferences.countryLabel")} error={countryError}>
        <Select
          value={state.country}
          onChange={(event) => {
            onChange({ country: event.target.value });
          }}
        >
          <option value="">{t(locale, "onboarding", "preferences.countryPlaceholder")}</option>
          {countryOptions(locale).map((option) => (
            <option key={option.code} value={option.code}>
              {option.label}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t(locale, "onboarding", "preferences.cityLabel")}>
        <Input
          value={state.city}
          maxLength={PREFERENCE_BOUNDS.city.maxLength}
          onChange={(event) => {
            onChange({ city: event.target.value });
          }}
        />
      </Field>
    </div>
  );
}

/**
 * "Work modes" and "Employment types": two borderless fieldsets of checkbox rows, side by side (gap 32). The rows
 * are the design's 36 px on a desktop; on a phone they are the full 44 px (the site's touch-target floor, which the
 * responsive e2e measures on the label's box), a deliberate difference from the phone render.
 */
function CheckboxFieldsets({
  locale,
  state,
  onChange,
  workModesError,
}: Readonly<PreferencesFieldsProps>): ReactElement {
  const workModesErrorId = useId();
  const legend = "m-0 px-0.5 pb-1.5 text-[13px] font-semibold text-text";
  const compact = useIsPhone() !== true;
  return (
    <div className="flex flex-wrap gap-8">
      <fieldset
        className="m-0 border-none p-0"
        aria-invalid={workModesError ? true : undefined}
        aria-describedby={workModesError ? workModesErrorId : undefined}
      >
        <legend className={legend}>{t(locale, "onboarding", "preferences.workModesLabel")}</legend>
        {WORK_MODE_OPTIONS.map((mode) => (
          <CheckboxRow
            key={mode}
            compact={compact}
            // eslint-disable-next-line security/detect-object-injection -- `mode` comes from the fixed WORK_MODE_OPTIONS list, never request input.
            label={t(locale, "onboarding", WORK_MODE_LABEL_KEYS[mode])}
            checked={state.workModes.includes(mode)}
            onChange={(on) => {
              onChange({ workModes: on ? [...without(state.workModes, mode), mode] : without(state.workModes, mode) });
            }}
          />
        ))}
        {workModesError && (
          <p id={workModesErrorId} role="alert" className="m-0 text-[13px] leading-[1.6] text-danger">
            {workModesError}
          </p>
        )}
      </fieldset>
      <fieldset className="m-0 border-none p-0">
        <legend className={legend}>{t(locale, "onboarding", "preferences.employmentTypesLabel")}</legend>
        {EMPLOYMENT_TYPES.map((type) => (
          <CheckboxRow
            key={type}
            compact={compact}
            label={t(
              locale,
              "onboarding",
              type === "employee" ? "preferences.employmentEmployee" : "preferences.employmentContractor",
            )}
            checked={state.employmentTypes.includes(type)}
            onChange={(on) => {
              onChange({
                employmentTypes: on
                  ? [...without(state.employmentTypes, type), type]
                  : without(state.employmentTypes, type),
              });
            }}
          />
        ))}
      </fieldset>
    </div>
  );
}

/**
 * The amount as the user typed it. Keeping the draft apart from the number means "12." and "1.5" survive typing;
 * an unreadable draft reaches the form as NaN, which its salary check turns into the amount message.
 */
function AmountInput({
  value,
  onChange,
}: Readonly<{ value: number | undefined; onChange: (next: number | undefined) => void }>) {
  const [draft, setDraft] = useState(value === undefined ? "" : String(value));
  useEffect(() => {
    setDraft((current) =>
      Object.is(Number(current), value) || (current === "" && value === undefined) ? current : String(value ?? ""),
    );
  }, [value]);
  return (
    <Input
      type="text"
      inputMode="decimal"
      value={draft}
      onChange={(event) => {
        setDraft(event.target.value);
        onChange(event.target.value.trim() === "" ? undefined : Number(event.target.value));
      }}
    />
  );
}

/** The offered currencies, plus a stored one the list lacks (EUR, say), so it stays selected and saved (v0-37). */
function currencyChoices(stored: string): readonly string[] {
  return stored === "" || (CURRENCY_OPTIONS as readonly string[]).includes(stored)
    ? CURRENCY_OPTIONS
    : [...CURRENCY_OPTIONS, stored];
}

function SalaryRow({ locale, state, onChange, salaryError }: Readonly<PreferencesFieldsProps>): ReactElement {
  return (
    <div className={GRID}>
      <Field label={t(locale, "onboarding", "preferences.salaryAmountLabel")} error={salaryError}>
        <AmountInput
          value={state.salaryAmount}
          onChange={(salaryAmount) => {
            onChange({ salaryAmount });
          }}
        />
      </Field>
      <Field label={t(locale, "onboarding", "preferences.salaryCurrencyLabel")}>
        <Select
          value={state.salaryCurrency}
          onChange={(event) => {
            onChange({ salaryCurrency: event.target.value });
          }}
        >
          {currencyChoices(state.salaryCurrency).map((currency) => (
            <option key={currency} value={currency}>
              {currency}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t(locale, "onboarding", "preferences.salaryPeriodLabel")}>
        <Select
          value={state.salaryPeriod}
          onChange={(event) => {
            onChange({ salaryPeriod: event.target.value });
          }}
        >
          {PERIOD_OPTIONS.map((period) => (
            <option key={period} value={period}>
              {t(locale, "onboarding", `preferences.period.${period}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t(locale, "onboarding", "preferences.salaryBasisLabel")}>
        <Select
          value={state.salaryBasis}
          onChange={(event) => {
            onChange({ salaryBasis: event.target.value === "net" ? "net" : "gross" });
          }}
        >
          {BASIS_OPTIONS.map((basis) => (
            <option key={basis} value={basis}>
              {t(locale, "onboarding", `preferences.basis.${basis}`)}
            </option>
          ))}
        </Select>
      </Field>
    </div>
  );
}

export function PreferencesFields(props: Readonly<PreferencesFieldsProps>): ReactElement {
  const { locale, state, onChange } = props;
  const compact = useIsPhone() !== true;
  return (
    <div className="flex flex-col gap-[18px]">
      <LocationRow {...props} />
      <CheckboxFieldsets {...props} />
      <SalaryRow {...props} />
      <CheckboxRow
        compact={compact}
        label={t(locale, "onboarding", "preferences.includeNoSalary")}
        checked={state.includeNoSalary}
        onChange={(on) => {
          onChange({ includeNoSalary: on });
        }}
      />
      <TagInput
        label={t(locale, "onboarding", "preferences.excludedLabel")}
        description={t(locale, "onboarding", "preferences.excludedHint")}
        placeholder={t(locale, "onboarding", "preferences.excludedPlaceholder")}
        value={state.excludeKeywords}
        onChange={(next) => {
          onChange({ excludeKeywords: next });
        }}
        maxItems={PREFERENCE_BOUNDS.excluded_keywords.maxItems}
        maxLength={PREFERENCE_BOUNDS.excluded_keywords.maxLength}
        {...tagMessages(locale)}
      />
    </div>
  );
}
