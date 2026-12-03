"use client";

import type { ReactElement } from "react";

import type { ProfileFormState } from "@/app/[locale]/(app)/profile/profile-form-state";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { SwitchRow } from "@/components/ui/switch-row";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

const COUNTRIES = ["CL", "MX", "BR", "CO", "AR", "PE"] as const;
const WORK_MODES = ["remote", "hybrid", "onsite"] as const;
const EMPLOYMENT_TYPES = ["employee", "contractor"] as const;
const CURRENCIES = ["USD", "CLP", "BRL", "MXN", "COP", "ARS"] as const;
const PERIODS = ["month", "year", "hour"] as const;
const BASES = ["gross", "net"] as const;

function toggle<T>(list: readonly T[], value: T): T[] {
  return list.includes(value) ? list.filter((item) => item !== value) : [...list, value];
}

/** Country/city (T093): preferences are always editable (PRD F2), never blocked. */
export function LocationFields({
  locale,
  state,
  onChange,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
}): ReactElement {
  return (
    <div className="flex flex-wrap gap-4">
      <Field label={t(locale, "settings", "profile.fields.country.label")} className="min-w-[160px]">
        <Select
          value={state.country}
          onChange={(event) => {
            onChange({ country: event.target.value });
          }}
        >
          <option value="" />
          {COUNTRIES.map((code) => (
            <option key={code} value={code}>
              {t(locale, "settings", `profile.fields.country.options.${code}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t(locale, "settings", "profile.fields.city.label")} className="min-w-[160px]">
        <Input
          value={state.city}
          onChange={(event) => {
            onChange({ city: event.target.value });
          }}
        />
      </Field>
    </div>
  );
}

export function WorkModesFields({
  locale,
  state,
  onChange,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
}): ReactElement {
  return (
    <div className="flex flex-col gap-1">
      <span className="text-sm font-medium text-text">{t(locale, "settings", "profile.fields.workModes.heading")}</span>
      {WORK_MODES.map((mode) => (
        <SwitchRow
          key={mode}
          label={t(locale, "settings", `profile.fields.workModes.${mode}`)}
          checked={state.workModes.includes(mode)}
          onCheckedChange={() => {
            onChange({ workModes: toggle(state.workModes, mode) });
          }}
        />
      ))}
    </div>
  );
}

export function EmploymentTypeFields({
  locale,
  state,
  onChange,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
}): ReactElement {
  return (
    <div className="flex flex-col gap-1">
      <span className="text-sm font-medium text-text">
        {t(locale, "settings", "profile.fields.employmentTypes.heading")}
      </span>
      {EMPLOYMENT_TYPES.map((type) => (
        <SwitchRow
          key={type}
          label={t(locale, "settings", `profile.fields.employmentTypes.${type}`)}
          checked={state.employmentTypes.includes(type)}
          onCheckedChange={() => {
            onChange({ employmentTypes: toggle(state.employmentTypes, type) });
          }}
        />
      ))}
    </div>
  );
}

export function MinSalaryFields({
  locale,
  state,
  onChange,
  amountError,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
  readonly amountError: string | undefined;
}): ReactElement {
  return (
    <div className="flex flex-col gap-3">
      <span className="text-sm font-medium text-text">{t(locale, "settings", "profile.fields.minSalary.heading")}</span>
      <div className="flex flex-wrap gap-4">
        <Field
          label={t(locale, "settings", "profile.fields.minSalary.amountLabel")}
          error={amountError}
          className="w-32"
        >
          <Input
            type="number"
            min={0}
            value={state.salaryAmount ?? ""}
            onChange={(event) => {
              onChange({ salaryAmount: event.target.value === "" ? undefined : Number(event.target.value) });
            }}
          />
        </Field>
        <Field label={t(locale, "settings", "profile.fields.minSalary.currencyLabel")} className="w-28">
          <Select
            value={state.salaryCurrency}
            onChange={(event) => {
              onChange({ salaryCurrency: event.target.value });
            }}
          >
            {CURRENCIES.map((currency) => (
              <option key={currency} value={currency}>
                {currency}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t(locale, "settings", "profile.fields.minSalary.periodLabel")} className="w-28">
          <Select
            value={state.salaryPeriod}
            onChange={(event) => {
              onChange({ salaryPeriod: event.target.value });
            }}
          >
            {PERIODS.map((period) => (
              <option key={period} value={period}>
                {t(locale, "settings", `profile.fields.minSalary.periods.${period}`)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t(locale, "settings", "profile.fields.minSalary.basisLabel")} className="w-28">
          <Select
            value={state.salaryBasis}
            onChange={(event) => {
              onChange({ salaryBasis: event.target.value as "gross" | "net" });
            }}
          >
            {BASES.map((basis) => (
              <option key={basis} value={basis}>
                {t(locale, "settings", `profile.fields.minSalary.bases.${basis}`)}
              </option>
            ))}
          </Select>
        </Field>
      </div>
    </div>
  );
}

export function LeadershipFields({
  locale,
  state,
  onChange,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
}): ReactElement {
  return (
    <div className="flex flex-col gap-3">
      <span className="text-sm font-medium text-text">
        {t(locale, "settings", "profile.fields.leadership.heading")}
      </span>
      <div className="flex flex-wrap gap-4">
        <Field label={t(locale, "settings", "profile.fields.leadership.peopleManagedLabel")} className="w-32">
          <Input
            type="number"
            min={0}
            value={state.peopleManaged ?? ""}
            onChange={(event) => {
              onChange({ peopleManaged: event.target.value === "" ? undefined : Number(event.target.value) });
            }}
          />
        </Field>
        <Field label={t(locale, "settings", "profile.fields.leadership.yearsLabel")} className="w-32">
          <Input
            type="number"
            min={0}
            value={state.leadershipYears ?? ""}
            onChange={(event) => {
              onChange({ leadershipYears: event.target.value === "" ? undefined : Number(event.target.value) });
            }}
          />
        </Field>
      </div>
    </div>
  );
}
