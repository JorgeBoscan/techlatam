"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { type Language, LANGUAGES } from "@/lib/job-taxonomy";
import { useProfile } from "@/lib/queries/me";

import { EMPTY_FACET_FILTERS, type TodayFacetFilters } from "../types";
import { CheckboxGroup, CheckboxRow, FilterFieldset } from "./checkbox-group";
import { employmentTypeOptions, roleFamilyOptions, seniorityOptions, workModeOptions } from "./filter-options";
import { SalaryFieldset } from "./salary-fieldset";

/** The profile's languages that the job taxonomy knows (the design's "languages I have"). */
function useMyLanguages(): readonly Language[] {
  const profile = useProfile();
  const codes = (profile.data?.languages ?? []).map((language) => language.code);
  return LANGUAGES.filter((language) => codes.includes(language));
}

/**
 * Today.dc.html's filter fieldsets, as one piece of content shared by the desktop `<aside>` and the phone dialog
 * (one state object drives both layouts). "Languages required" is the design's single checkbox: on, it filters by
 * the profile's own languages.
 */
export function FiltersContent({
  locale,
  filters,
  onChange,
  compact = true,
}: {
  readonly locale: Locale;
  readonly filters: TodayFacetFilters;
  readonly onChange: (filters: TodayFacetFilters) => void;
  /** `false` in the phone dialog (44 px rows); the aside keeps the design's 36 px. */
  readonly compact?: boolean;
}): ReactElement {
  const myLanguages = useMyLanguages();
  const groupProps = { compact } as const;

  return (
    <>
      <CheckboxGroup
        {...groupProps}
        legend={t(locale, "today", "filters.workMode.legend")}
        options={workModeOptions(locale)}
        selected={filters.workMode}
        onChange={(workMode) => {
          onChange({ ...filters, workMode });
        }}
      />
      <CheckboxGroup
        {...groupProps}
        legend={t(locale, "today", "filters.roleFamily.legend")}
        options={roleFamilyOptions(locale)}
        selected={filters.roleFamily}
        onChange={(roleFamily) => {
          onChange({ ...filters, roleFamily });
        }}
      />
      <CheckboxGroup
        {...groupProps}
        legend={t(locale, "today", "filters.seniority.legend")}
        options={seniorityOptions(locale)}
        selected={filters.seniority}
        onChange={(seniority) => {
          onChange({ ...filters, seniority });
        }}
      />
      <CheckboxGroup
        {...groupProps}
        legend={t(locale, "today", "filters.employmentType.legend")}
        options={employmentTypeOptions(locale)}
        selected={filters.employmentType}
        onChange={(employmentType) => {
          onChange({ ...filters, employmentType });
        }}
      />
      <FilterFieldset legend={t(locale, "today", "filters.language.legend")}>
        <CheckboxRow
          label={t(locale, "today", "filters.language.mine")}
          checked={filters.language.length > 0}
          compact={compact}
          onChange={(checked) => {
            onChange({ ...filters, language: checked ? myLanguages : [] });
          }}
        />
      </FilterFieldset>
      <SalaryFieldset locale={locale} filters={filters} onChange={onChange} compact={compact} />
      <button
        type="button"
        onClick={() => {
          onChange(EMPTY_FACET_FILTERS);
        }}
        className="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-lg border border-border bg-surface px-3.5 py-[9px] text-sm font-semibold whitespace-nowrap text-text"
      >
        {t(locale, "today", "filters.reset")}
      </button>
    </>
  );
}
