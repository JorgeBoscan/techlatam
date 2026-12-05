"use client";

import type { ReactElement } from "react";
import { useId } from "react";

import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { TodayFacetFilters } from "../types";
import { CheckboxRow, FilterFieldset } from "./checkbox-group";

/**
 * F9's salary filter: "only jobs that publish a salary" (a checkbox row, as Today.dc.html draws it) plus the
 * minimum (a 13 / 600 label over a 46 px number input).
 */
export function SalaryFieldset({
  locale,
  filters,
  onChange,
  compact,
}: {
  readonly locale: Locale;
  readonly filters: TodayFacetFilters;
  readonly onChange: (filters: TodayFacetFilters) => void;
  readonly compact: boolean;
}): ReactElement {
  const minSalaryId = useId();

  return (
    <FilterFieldset legend={t(locale, "today", "filters.salary.legend")}>
      <CheckboxRow
        label={t(locale, "today", "filters.salary.onlySalaried")}
        checked={filters.onlySalaried}
        compact={compact}
        onChange={(onlySalaried) => {
          onChange({ ...filters, onlySalaried });
        }}
      />
      <div className="flex flex-col gap-1.5">
        <label htmlFor={minSalaryId} className="text-[13px] font-semibold text-text">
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
      </div>
    </FilterFieldset>
  );
}
