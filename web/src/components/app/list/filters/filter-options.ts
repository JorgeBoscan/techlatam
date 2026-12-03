import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { EmploymentType, Language, RoleFamily, Seniority, WorkMode } from "@/lib/job-taxonomy";
import { EMPLOYMENT_TYPES, LANGUAGES, ROLE_FAMILIES, SENIORITIES, WORK_MODES } from "@/lib/job-taxonomy";

export interface FilterOption<T extends string> {
  readonly value: T;
  readonly label: string;
}

/**
 * The six facets' option lists, each built from the taxonomy the mock
 * fixture exports (Review Guidance #9: "options come from data, not a
 * literal list in a component") and labelled through the `today`
 * namespace. A real taxonomy endpoint would replace the imports above
 * with a fetched list; every call site below already takes the list as
 * data, so that swap touches only this file.
 */
export function workModeOptions(locale: Locale): FilterOption<WorkMode>[] {
  return WORK_MODES.map((value) => ({ value, label: t(locale, "today", `filters.workMode.${value}`) }));
}

export function roleFamilyOptions(locale: Locale): FilterOption<RoleFamily>[] {
  return ROLE_FAMILIES.map((value) => ({ value, label: t(locale, "today", `filters.roleFamily.${value}`) }));
}

export function seniorityOptions(locale: Locale): FilterOption<Seniority>[] {
  return SENIORITIES.map((value) => ({ value, label: t(locale, "today", `filters.seniority.${value}`) }));
}

export function employmentTypeOptions(locale: Locale): FilterOption<EmploymentType>[] {
  return EMPLOYMENT_TYPES.map((value) => ({ value, label: t(locale, "today", `filters.employmentType.${value}`) }));
}

export function languageOptions(locale: Locale): FilterOption<Language>[] {
  return LANGUAGES.map((value) => ({ value, label: t(locale, "today", `filters.language.${value}`) }));
}
