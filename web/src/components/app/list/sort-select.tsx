"use client";

import type { ReactElement } from "react";
import { useId } from "react";

import { Select } from "@/components/ui/select";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { TodaySort } from "./types";

/**
 * F9's sort control (FR-033/T073): best match, newest, salary. A native
 * `<select>` (`web/AGENTS.md`'s preference over a custom listbox) whose
 * value is part of Today's query key, so changing it starts a fresh
 * `useInfiniteQuery` cache entry rather than appending to the old sort's
 * pages (T073 edge case).
 */
export function SortSelect({
  locale,
  sort,
  onChange,
  hideLabel = false,
}: {
  readonly locale: Locale;
  readonly sort: TodaySort;
  readonly onChange: (sort: TodaySort) => void;
  /** Phone: the label is there for assistive technology only (Today.dc.html `label[for=sort-m]` is off screen). */
  readonly hideLabel?: boolean;
}): ReactElement {
  const id = useId();
  return (
    <div className="flex items-center gap-2">
      <label htmlFor={id} className={hideLabel ? "sr-only" : "text-[13px] font-semibold text-text"}>
        {t(locale, "today", "sort.label")}
      </label>
      <Select
        id={id}
        value={sort}
        onChange={(event) => {
          onChange(event.target.value as TodaySort);
        }}
      >
        <option value="match">{t(locale, "today", "sort.match")}</option>
        <option value="newest">{t(locale, "today", "sort.newest")}</option>
        <option value="salary">{t(locale, "today", "sort.salary")}</option>
      </Select>
    </div>
  );
}
