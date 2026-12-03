"use client";

import type { ReactElement } from "react";
import { useId } from "react";

import { Input } from "@/components/ui/input";
import { SwitchRow } from "@/components/ui/switch-row";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { TodayFacetFilters } from "../types";

/**
 * F9's salary filter: "only jobs that publish a salary" plus a minimum.
 * Split out of `FiltersContent` to keep that component under the area
 * rules' 80-line-per-component limit, not for any reuse of its own.
 */
export function SalaryFieldset({
  locale,
  filters,
  onChange,
}: {
  readonly locale: Locale;
  readonly filters: TodayFacetFilters;
  readonly onChange: (filters: TodayFacetFilters) => void;
}): ReactElement {
  const minSalaryId = useId();

  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="pb-1 text-sm font-semibold text-text">{t(locale, "today", "filters.salary.legend")}</legend>
      <SwitchRow
        label={t(locale, "today", "filters.salary.onlySalaried")}
        checked={filters.onlySalaried}
        onCheckedChange={(onlySalaried) => {
          onChange({ ...filters, onlySalaried });
        }}
      />
      <label htmlFor={minSalaryId} className="text-sm text-text">
        {t(locale, "today", "filters.salary.minimumLabel")}
      </label>
      <Input
        id={minSalaryId}
        type="number"
        min={0}
        value={filters.minSalary ?? ""}
        onChange={(event) => {
          const raw = event.target.value;
          onChange({ ...filters, minSalary: raw === "" ? undefined : Number(raw) });
        }}
      />
    </fieldset>
  );
}
