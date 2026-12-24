"use client";

import { type ReactElement, useState } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { sourceName } from "../admin-table";
import { per100, type SortDirection, sortSourceValue, type SourceSortKey, type UsageProduct } from "./usage-model";
import { CardHead, CellValue, NOTE, UsageCard } from "./usage-parts";
import { SortButton } from "./usage-sort";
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

function sortName(locale: Locale, label: string, active: SortDirection | null): string {
  const sortedKey = active === "desc" ? "usage.product.sourceValue.sortedDesc" : "usage.product.sourceValue.sortedAsc";
  return t(locale, "admin", active ? sortedKey : "usage.product.sourceValue.sortBy", { column: label });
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
            const label = t(locale, "admin", `usage.product.sourceValue.${c.label}`);
            return (
              <Th
                key={c.key}
                width={c.width}
                right
                {...(active ? { sort: active === "desc" ? "descending" : "ascending" } : {})}
              >
                <SortButton
                  label={label}
                  name={sortName(locale, label, active)}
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
