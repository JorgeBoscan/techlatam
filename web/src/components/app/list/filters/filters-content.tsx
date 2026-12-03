"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { EMPTY_FACET_FILTERS, type TodayFacetFilters } from "../types";
import { CheckboxGroup } from "./checkbox-group";
import {
  employmentTypeOptions,
  languageOptions,
  roleFamilyOptions,
  seniorityOptions,
  workModeOptions,
} from "./filter-options";
import { SalaryFieldset } from "./salary-fieldset";

/**
 * The six filter dimensions (F9/FR-033), as one piece of content shared
 * by the desktop `<aside>` and the phone dialog (T072: "one state object
 * drives both layouts" — this component, not two copies of it, is how).
 */
export function FiltersContent({
  locale,
  filters,
  onChange,
}: {
  readonly locale: Locale;
  readonly filters: TodayFacetFilters;
  readonly onChange: (filters: TodayFacetFilters) => void;
}): ReactElement {
  return (
    <div className="flex flex-col gap-5">
      <CheckboxGroup
        legend={t(locale, "today", "filters.workMode.legend")}
        options={workModeOptions(locale)}
        selected={filters.workMode}
        onChange={(workMode) => {
          onChange({ ...filters, workMode });
        }}
      />
      <CheckboxGroup
        legend={t(locale, "today", "filters.roleFamily.legend")}
        options={roleFamilyOptions(locale)}
        selected={filters.roleFamily}
        onChange={(roleFamily) => {
          onChange({ ...filters, roleFamily });
        }}
      />
      <CheckboxGroup
        legend={t(locale, "today", "filters.seniority.legend")}
        options={seniorityOptions(locale)}
        selected={filters.seniority}
        onChange={(seniority) => {
          onChange({ ...filters, seniority });
        }}
      />
      <CheckboxGroup
        legend={t(locale, "today", "filters.employmentType.legend")}
        options={employmentTypeOptions(locale)}
        selected={filters.employmentType}
        onChange={(employmentType) => {
          onChange({ ...filters, employmentType });
        }}
      />
      <CheckboxGroup
        legend={t(locale, "today", "filters.language.legend")}
        options={languageOptions(locale)}
        selected={filters.language}
        onChange={(language) => {
          onChange({ ...filters, language });
        }}
      />
      <SalaryFieldset locale={locale} filters={filters} onChange={onChange} />
      <button
        type="button"
        onClick={() => {
          onChange(EMPTY_FACET_FILTERS);
        }}
        className="min-h-11 self-start rounded-[8px] border border-border px-4 text-sm font-medium text-text"
      >
        {t(locale, "today", "filters.clearAll")}
      </button>
    </div>
  );
}
