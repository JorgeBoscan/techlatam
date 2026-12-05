"use client";

import type { ReactElement } from "react";
import { useId } from "react";

import type { ProfileFormState } from "@/app/[locale]/(app)/profile/profile-form-state";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * "Leadership" of `Profile.dc.html`. The design draws one text input ("Led a team of [N]"); `profile.v1` holds two
 * numbers (people managed, years leading) and forbids free text, so the same cell holds two small number inputs.
 */
export function LeadershipFields({
  locale,
  state,
  onChange,
}: {
  readonly locale: Locale;
  readonly state: ProfileFormState;
  readonly onChange: (patch: Partial<ProfileFormState>) => void;
}): ReactElement {
  const number = (value: string): number | undefined => (value === "" ? undefined : Number(value));
  const id = useId();
  return (
    <div role="group" aria-labelledby={`${id}-group`} className="flex min-w-0 flex-col gap-1.5">
      <span id={`${id}-group`} className="text-[13px] font-semibold text-text">
        {t(locale, "onboarding", "profilePage.leadershipLabel")}
      </span>
      <div className="grid grid-cols-2 gap-2">
        <NumberField
          id={`${id}-people`}
          label={t(locale, "onboarding", "profilePage.leadershipPeople")}
          value={state.peopleManaged}
          onChange={(value) => {
            onChange({ peopleManaged: number(value) });
          }}
        />
        <NumberField
          id={`${id}-years`}
          label={t(locale, "onboarding", "profilePage.leadershipYears")}
          value={state.leadershipYears}
          onChange={(value) => {
            onChange({ leadershipYears: number(value) });
          }}
        />
      </div>
    </div>
  );
}

/** A number input with its own label, drawn above it and kept once a number is typed (the name never rests on a placeholder). */
function NumberField({
  id,
  label,
  value,
  onChange,
}: {
  readonly id: string;
  readonly label: string;
  readonly value: number | undefined;
  readonly onChange: (value: string) => void;
}): ReactElement {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-xs text-muted">
        {label}
      </label>
      <Input
        id={id}
        type="number"
        min={0}
        value={value ?? ""}
        onChange={(event) => {
          onChange(event.target.value);
        }}
      />
    </div>
  );
}
