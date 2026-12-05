import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { employmentTypeOptions, roleFamilyOptions, seniorityOptions, workModeOptions } from "../filters/filter-options";
import type { TodayFacetFilters } from "../types";

/**
 * A human-readable summary of the active filters (T075: "the no-matches
 * state lists the active filters"), e.g. "Remote, Hybrid · Senior". Pure
 * label lookups, in the same order `FiltersContent` renders the
 * fieldsets, so the summary and the panel never disagree on order.
 */
export function describeActiveFilters(locale: Locale, filters: TodayFacetFilters): string {
  const groups: string[] = [];
  const labelsFor = <T extends string>(
    selected: readonly T[],
    options: readonly { value: T; label: string }[],
  ): string =>
    options
      .filter((option) => selected.includes(option.value))
      .map((option) => option.label)
      .join(", ");

  const workMode = labelsFor(filters.workMode, workModeOptions(locale));
  const roleFamily = labelsFor(filters.roleFamily, roleFamilyOptions(locale));
  const seniority = labelsFor(filters.seniority, seniorityOptions(locale));
  const employmentType = labelsFor(filters.employmentType, employmentTypeOptions(locale));
  const language = filters.language.length > 0 ? t(locale, "today", "filters.language.legend") : "";

  for (const label of [workMode, roleFamily, seniority, employmentType, language]) {
    if (label) groups.push(label);
  }
  if (filters.onlySalaried || filters.minSalary !== undefined) {
    groups.push(t(locale, "today", "filters.salary.legend"));
  }
  return groups.join(" · ");
}
