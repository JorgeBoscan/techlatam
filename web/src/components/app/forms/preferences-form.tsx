"use client";

import type { QueryClient } from "@tanstack/react-query";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import type { ReactElement } from "react";
import { useEffect, useId, useState } from "react";

import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { SwitchRow } from "@/components/ui/switch-row";
import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { keys } from "@/lib/queries/keys";
import { usePreferences, useUpdatePreferences } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { FormActions, PrimaryButton, SecondaryButton, tagHint, tagMessages } from "./form-kit";
import {
  countryOptions,
  CURRENCY_OPTIONS,
  SENIORITY_OPTIONS,
  WORK_MODE_LABEL_KEYS,
  WORK_MODE_OPTIONS,
  type WorkModeOption,
} from "./onboarding-options";
import { useAnnounceOnboardingNavigation } from "./onboarding-shell";
import { stepPath } from "./onboarding-steps";
import { PREFERENCE_BOUNDS } from "./profile-document";

type Router = ReturnType<typeof useRouter>;
type AnnounceNavigation = ReturnType<typeof useAnnounceOnboardingNavigation>;

/**
 * Review cycle 2, finding 1, and review cycle 6, finding 1 (the second
 * half of the same race): `useUpdatePreferences`'s own hook-level
 * `onSuccess` (src/lib/queries/me.ts) fires `void
 * queryClient.invalidateQueries({session})` UNAWAITED, so its timing
 * relative to this `onSuccess` is not guaranteed either way — it is NOT
 * reliably ahead of the route transition, as an earlier version of this
 * comment claimed.
 *
 * Announcing "list" first makes the shell's redirect guard read
 * `requested` as the step being navigated TO rather than the stale
 * pathname (rule 1: stops the guard reading step 2's own page, now that
 * both halves are saved, as "onboarding already finished, bounce to
 * Today").
 *
 * That alone is not enough: with `requested` now correctly "list",
 * rule 2 asks whether `state.has_preferences` is true — and the session
 * query can still be serving the stale snapshot from before this
 * submit, so it still reads `false` and sends the user to "preferences"
 * (or "profile") instead of letting them land on step 3. Awaiting the
 * invalidation here, after the announce, closes that: the shell only
 * re-reads the guard once the session is fresh, and the announce has
 * already made sure it reads the fresh data against the right
 * `requested` value.
 */
async function advanceToList(
  locale: Locale,
  router: Router,
  queryClient: QueryClient,
  announceNavigation: AnnounceNavigation,
): Promise<void> {
  announceNavigation("list");
  await queryClient.invalidateQueries({ queryKey: keys.me.session() });
  router.push(stepPath(locale, "list"));
}

type Preferences = components["schemas"]["Preferences"];

interface PreferencesFormValues {
  target_titles: string[];
  languages: string[];
  domains: string[];
  excluded_keywords: string[];
  seniority: string;
  country: string;
  work_modes: WorkModeOption[];
  salaryAmount: string;
  salaryCurrency: string;
}

const EMPTY_VALUES: PreferencesFormValues = {
  target_titles: [],
  languages: [],
  domains: [],
  excluded_keywords: [],
  seniority: "",
  country: "",
  work_modes: [],
  salaryAmount: "",
  salaryCurrency: "",
};

/** The two form fields `min_salary` round-trips to, or a blank pair when the account has none. */
function salaryFormValues(minSalary: Preferences["min_salary"]): { salaryAmount: string; salaryCurrency: string } {
  if (!minSalary) {
    return { salaryAmount: "", salaryCurrency: "" };
  }
  return { salaryAmount: String(minSalary.amount), salaryCurrency: minSalary.currency };
}

function fromPreferences(preferences: Preferences): PreferencesFormValues {
  const salary = salaryFormValues(preferences.min_salary);
  return {
    target_titles: preferences.target_titles ?? [],
    languages: preferences.languages ?? [],
    domains: preferences.domains ?? [],
    excluded_keywords: preferences.excluded_keywords ?? [],
    seniority: preferences.seniority ?? "",
    country: preferences.country ?? "",
    work_modes: (preferences.work_modes ?? []).filter((mode): mode is WorkModeOption =>
      (WORK_MODE_OPTIONS as readonly string[]).includes(mode),
    ),
    ...salary,
  };
}

type SalaryResult = { ok: true; min_salary: Preferences["min_salary"] } | { ok: false; message: string };

/**
 * Both halves of a minimum-salary filter, or neither (T066): there is
 * no exchange rate in v0 (PRD §12.1), so a currency without an amount
 * — or the reverse — is not a usable filter, and the user is told why
 * rather than having it silently dropped.
 */
function validateSalary(locale: Locale, amount: string, currency: string): SalaryResult {
  if (amount.trim() === "" && currency.trim() === "") {
    return { ok: true, min_salary: null };
  }
  if (amount.trim() === "" || currency.trim() === "") {
    return { ok: false, message: t(locale, "onboarding", "preferences.salaryIncomplete") };
  }
  const parsed = Number(amount);
  const { min, max } = PREFERENCE_BOUNDS.min_salary;
  if (!Number.isFinite(parsed) || parsed < min || parsed > max) {
    return { ok: false, message: t(locale, "onboarding", "preferences.salaryRange", { min, max }) };
  }
  return { ok: true, min_salary: { amount: parsed, currency } };
}

/**
 * Review cycle 1, non-blocking item: `languages` is capped at 2
 * characters here but was never checked against the shape the contract
 * actually requires, so a value like "XY" reached the API and came back
 * a 400 — the one preferences field whose message was not already
 * client-side, unlike every other field in this form. Reuses
 * `errors.badLanguageCode`, the same message `profile-document.ts`'s
 * schema validator gives its own (differently shaped) `languages` field.
 */
function invalidLanguage(locale: Locale, languages: readonly string[]): string | null {
  if (languages.every((code) => /^[a-z]{2}$/.test(code))) return null;
  const field = t(locale, "onboarding", "preferences.languagesLabel");
  return t(locale, "onboarding", "errors.badLanguageCode", { field });
}

function toPreferences(values: PreferencesFormValues, salary: Preferences["min_salary"]): Preferences {
  const preferences: Preferences = {};
  if (values.target_titles.length > 0) preferences.target_titles = values.target_titles;
  if (values.languages.length > 0) preferences.languages = values.languages;
  if (values.domains.length > 0) preferences.domains = values.domains;
  if (values.excluded_keywords.length > 0) preferences.excluded_keywords = values.excluded_keywords;
  if (values.seniority !== "") preferences.seniority = values.seniority;
  if (values.country !== "") preferences.country = values.country;
  if (values.work_modes.length > 0) preferences.work_modes = values.work_modes;
  if (salary) preferences.min_salary = salary;
  return preferences;
}

type FieldSetter = <K extends keyof PreferencesFormValues>(key: K, value: PreferencesFormValues[K]) => void;

interface SectionProps {
  locale: Locale;
  values: PreferencesFormValues;
  field: FieldSetter;
}

/** The four `TagInput` fields FR-050 exercises for preferences. */
function TagFields({
  locale,
  values,
  field,
  languagesError,
}: Readonly<SectionProps & { languagesError: string | null }>): ReactElement {
  const tags = tagMessages(locale);

  return (
    <>
      <TagInput
        label={t(locale, "onboarding", "preferences.targetTitlesLabel")}
        description={tagHint(locale, t(locale, "onboarding", "preferences.targetTitlesHint"))}
        value={values.target_titles}
        onChange={(next) => {
          field("target_titles", next);
        }}
        maxItems={PREFERENCE_BOUNDS.target_titles.maxItems}
        maxLength={PREFERENCE_BOUNDS.target_titles.maxLength}
        {...tags}
      />
      <TagInput
        label={t(locale, "onboarding", "preferences.languagesLabel")}
        description={tagHint(locale, t(locale, "onboarding", "preferences.languagesHint"))}
        error={languagesError ?? undefined}
        value={values.languages}
        onChange={(next) => {
          field("languages", next);
        }}
        maxItems={PREFERENCE_BOUNDS.languages.maxItems}
        maxLength={PREFERENCE_BOUNDS.languages.maxLength}
        {...tags}
      />
      <TagInput
        label={t(locale, "onboarding", "preferences.domainsLabel")}
        description={tagHint(locale, t(locale, "onboarding", "preferences.domainsHint"))}
        value={values.domains}
        onChange={(next) => {
          field("domains", next);
        }}
        maxItems={PREFERENCE_BOUNDS.domains.maxItems}
        maxLength={PREFERENCE_BOUNDS.domains.maxLength}
        {...tags}
      />
      <TagInput
        label={t(locale, "onboarding", "preferences.excludedLabel")}
        description={tagHint(locale, t(locale, "onboarding", "preferences.excludedHint"))}
        value={values.excluded_keywords}
        onChange={(next) => {
          field("excluded_keywords", next);
        }}
        maxItems={PREFERENCE_BOUNDS.excluded_keywords.maxItems}
        maxLength={PREFERENCE_BOUNDS.excluded_keywords.maxLength}
        {...tags}
      />
    </>
  );
}

/** Seniority and country — the single-value `Select` filters. */
function SingleValueFields({ locale, values, field }: Readonly<SectionProps>): ReactElement {
  const seniorityId = useId();
  const countryId = useId();

  return (
    <>
      <Field label={t(locale, "onboarding", "preferences.seniorityLabel")} id={seniorityId}>
        <Select
          id={seniorityId}
          value={values.seniority}
          onChange={(event) => {
            field("seniority", event.target.value);
          }}
        >
          <option value="">{t(locale, "onboarding", "preferences.seniorityPlaceholder")}</option>
          {SENIORITY_OPTIONS.map((option) => (
            <option key={option} value={option}>
              {t(locale, "onboarding", `seniorityOptions.${option}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t(locale, "onboarding", "preferences.countryLabel")} id={countryId}>
        <Select
          id={countryId}
          value={values.country}
          onChange={(event) => {
            field("country", event.target.value);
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
    </>
  );
}

/** One independent toggle per work mode (T066): `Preferences.work_modes` is an array, so each mode is its own on/off, not a single-select. */
function WorkModesFieldset({
  locale,
  workModes,
  onToggle,
}: Readonly<{
  locale: Locale;
  workModes: WorkModeOption[];
  onToggle: (mode: WorkModeOption, checked: boolean) => void;
}>): ReactElement {
  return (
    <fieldset className="flex flex-col gap-1">
      <legend className="mb-1 text-sm font-semibold text-text">
        {t(locale, "onboarding", "preferences.workModesLabel")}
      </legend>
      {WORK_MODE_OPTIONS.map((mode) => (
        <SwitchRow
          key={mode}
          // eslint-disable-next-line security/detect-object-injection -- `mode` comes from the fixed `WORK_MODE_OPTIONS` list above, never request input.
          label={t(locale, "onboarding", WORK_MODE_LABEL_KEYS[mode])}
          checked={workModes.includes(mode)}
          onCheckedChange={(checked) => {
            onToggle(mode, checked);
          }}
        />
      ))}
    </fieldset>
  );
}

interface SalaryFieldsProps {
  locale: Locale;
  values: PreferencesFormValues;
  field: FieldSetter;
  salaryError: string | null;
}

/** Amount plus currency, never implying a conversion between them (T066, PRD §12.1). */
function SalaryFields({ locale, values, field, salaryError }: Readonly<SalaryFieldsProps>): ReactElement {
  const currencyId = useId();

  return (
    <div className="grid gap-5 sm:grid-cols-2">
      <Field
        label={t(locale, "onboarding", "preferences.salaryAmountLabel")}
        description={t(locale, "onboarding", "preferences.salaryAmountHint")}
        error={salaryError ?? undefined}
      >
        <Input
          type="text"
          inputMode="decimal"
          value={values.salaryAmount}
          onChange={(event) => {
            field("salaryAmount", event.target.value);
          }}
        />
      </Field>
      <Field label={t(locale, "onboarding", "preferences.salaryCurrencyLabel")} id={currencyId}>
        <Select
          id={currencyId}
          value={values.salaryCurrency}
          onChange={(event) => {
            field("salaryCurrency", event.target.value);
          }}
        >
          <option value="" />
          {CURRENCY_OPTIONS.map((currency) => (
            <option key={currency} value={currency}>
              {currency}
            </option>
          ))}
        </Select>
      </Field>
    </div>
  );
}

function PreferencesIntro({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <h1 className="font-display text-2xl font-bold text-text">{t(locale, "onboarding", "preferences.heading")}</h1>
      <p className="text-sm text-muted">{t(locale, "onboarding", "preferences.lead")}</p>
      <p className="text-sm text-muted">{t(locale, "onboarding", "preferences.intro")}</p>
    </div>
  );
}

interface PreferencesFormProps {
  locale: Locale;
}

/**
 * Step 2 (T066): the four tag fields FR-050 exercises
 * (target titles, languages, domains, excluded keywords), plus the
 * single-value filters as `Select`/`SwitchRow`. "Preference changes
 * are never blocked" (PRD F2) — there is no cooldown path here either.
 */
export function PreferencesForm({ locale }: Readonly<PreferencesFormProps>): ReactElement {
  const router = useRouter();
  const queryClient = useQueryClient();
  const announceNavigation = useAnnounceOnboardingNavigation();
  const existing = usePreferences();
  const mutation = useUpdatePreferences();
  const [values, setValues] = useState<PreferencesFormValues>(EMPTY_VALUES);
  const [prefilled, setPrefilled] = useState(false);
  const [salaryError, setSalaryError] = useState<string | null>(null);
  const [languagesError, setLanguagesError] = useState<string | null>(null);

  useEffect(() => {
    if (!prefilled && existing.data !== undefined) {
      setValues(fromPreferences(existing.data));
      setPrefilled(true);
    }
  }, [existing.data, prefilled]);

  const field: FieldSetter = (key, value) => {
    setValues((current) => ({ ...current, [key]: value }));
  };

  function toggleWorkMode(mode: WorkModeOption, checked: boolean): void {
    field(
      "work_modes",
      checked ? [...values.work_modes, mode] : values.work_modes.filter((candidate) => candidate !== mode),
    );
  }

  function goBack(): void {
    router.push(stepPath(locale, "profile"));
  }

  function submit(): void {
    const salary = validateSalary(locale, values.salaryAmount, values.salaryCurrency);
    if (!salary.ok) {
      setSalaryError(salary.message);
      return;
    }
    setSalaryError(null);
    const languagesMessage = invalidLanguage(locale, values.languages);
    if (languagesMessage !== null) {
      setLanguagesError(languagesMessage);
      return;
    }
    setLanguagesError(null);
    mutation.mutate(toPreferences(values, salary.min_salary), {
      onSuccess: () => {
        // `UseMutateFunction`'s `onSuccess` is typed void-returning, not
        // `Promise`-returning, so the awaited body lives in the
        // module-level `advanceToList` and this call is `void`-ed rather
        // than `await`ed here.
        void advanceToList(locale, router, queryClient, announceNavigation);
      },
    });
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      className="flex flex-col gap-6"
    >
      <PreferencesIntro locale={locale} />

      <div className="grid gap-5 sm:grid-cols-2">
        <TagFields locale={locale} values={values} field={field} languagesError={languagesError} />
        <SingleValueFields locale={locale} values={values} field={field} />
      </div>

      <WorkModesFieldset locale={locale} workModes={values.work_modes} onToggle={toggleWorkMode} />
      <SalaryFields locale={locale} values={values} field={field} salaryError={salaryError} />

      {mutation.isError && <p className="text-sm text-danger">{t(locale, "onboarding", "preferences.submitError")}</p>}

      <FormActions>
        <SecondaryButton type="button" onClick={goBack} data-testid="preferences-back">
          {t(locale, "onboarding", "preferences.back")}
        </SecondaryButton>
        <PrimaryButton type="submit" disabled={mutation.isPending} data-testid="preferences-submit">
          {mutation.isPending
            ? t(locale, "onboarding", "preferences.submitting")
            : t(locale, "onboarding", "preferences.submit")}
        </PrimaryButton>
      </FormActions>
    </form>
  );
}
