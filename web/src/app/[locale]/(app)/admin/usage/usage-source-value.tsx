"use client";

import { type ReactElement, useState } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { sourceName } from "../admin-table";
import { per100, type SortDirection, sortSourceValue, type SourceSortKey, type UsageProduct } from "./usage-model";
import { CardHead, CellValue, NOTE, UsageCard } from "./usage-parts";
import { DataTable, Td, Th } from "./usage-table";

/** Source value: open, saved and applied jobs per source, sortable (default: applied per 100 open, high to low). */
const COLUMNS: readonly {
  readonly key: SourceSortKey;
  readonly label: "open" | "saved" | "applied" | "per100";
  readonly width: string;
}[] = [
  { key: "open", label: "open", width: "16%" },
  { key: "saved", label: "saved", width: "16%" },
  { key: "applied", label: "applied", width: "16%" },
  { key: "per100", label: "per100", width: "22%" },
];

const ARROWS = {
  none: "M8 9l4-4 4 4M8 15l4 4 4-4",
  desc: "M12 5v14M6 13l6 6 6-6",
  asc: "M12 19V5M6 11l6-6 6 6",
} as const;

function SortButton({
  locale,
  label,
  active,
  onSort,
}: {
  readonly locale: Locale;
  readonly label: string;
  readonly active: SortDirection | null;
  readonly onSort: () => void;
}): ReactElement {
  const sortedKey = active === "desc" ? "usage.product.sourceValue.sortedDesc" : "usage.product.sourceValue.sortedAsc";
  const key = active ? sortedKey : "usage.product.sourceValue.sortBy";
  const name = t(locale, "admin", key, { column: label });
  return (
    <button
      type="button"
      aria-label={name}
      onClick={onSort}
      className={`relative inline-flex min-h-8 cursor-pointer items-center gap-1 border-0 bg-transparent p-0 font-[inherit] text-[12px] font-semibold after:absolute after:-inset-y-1.5 after:inset-x-0 after:content-[''] ${active ? "text-text" : "text-muted"}`}
    >
      {label}
      <svg
        aria-hidden="true"
        width="12"
        height="12"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={active ? 2.6 : 2}
        strokeLinecap="round"
        strokeLinejoin="round"
        className={active ? "" : "opacity-50"}
      >
        <path d={ARROWS[active ?? "none"]} />
      </svg>
    </button>
  );
}

export function SourceValueCard({
  locale,
  data,
}: {
  readonly locale: Locale;
  readonly data: UsageProduct;
}): ReactElement {
  const [sort, setSort] = useState<{ key: SourceSortKey; direction: SortDirection }>({
    key: "per100",
    direction: "desc",
  });
  const rows = sortSourceValue(data.source_value, sort.key, sort.direction);
  const pick = (key: SourceSortKey): void => {
    setSort((now) => ({ key, direction: now.key === key && now.direction === "desc" ? "asc" : "desc" }));
  };
  return (
    <UsageCard grow="flex-[1_1_100%]" testId="usage-source-value">
      <CardHead
        title={t(locale, "admin", "usage.product.sourceValue.title")}
        aside={<p className={NOTE}>{t(locale, "admin", "usage.product.sourceValue.subtitle")}</p>}
      />
      <DataTable
        locale={locale}
        head={[
          <Th key="s" width="30%">
            {t(locale, "admin", "usage.product.sourceValue.source")}
          </Th>,
          ...COLUMNS.map((c) => {
            const active = sort.key === c.key ? sort.direction : null;
            return (
              <Th
                key={c.key}
                width={c.width}
                right
                {...(active ? { sort: active === "desc" ? "descending" : "ascending" } : {})}
              >
                <SortButton
                  locale={locale}
                  label={t(locale, "admin", `usage.product.sourceValue.${c.label}`)}
                  active={active}
                  onSort={() => {
                    pick(c.key);
                  }}
                />
              </Th>
            );
          }),
        ]}
        rows={rows.map((r) => {
          const per = per100(r);
          return (
            <tr key={r.source}>
              <Th row>{sourceName(r.source)}</Th>
              <Td right>{formatNumber(locale, r.open)}</Td>
              <Td right>
                <CellValue locale={locale} cell={r.saved} />
              </Td>
              <Td right>
                <CellValue locale={locale} cell={r.applied} />
              </Td>
              <Td right>
                {per === null ? (
                  <span className="text-muted">—</span>
                ) : (
                  formatNumber(locale, per, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
                )}
              </Td>
            </tr>
          );
        })}
      />
    </UsageCard>
  );
}
