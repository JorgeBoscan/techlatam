import type { ReactElement, ReactNode } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/** AdminUsage.dc.html `.tu-t` / `.tu-scroll`: the tables of every tab. They scroll inside their card on a phone. */
const CELL = "border-b border-border px-3 py-2.5 align-middle";

export function Th({
  children,
  width,
  right = false,
  row = false,
  sort,
}: {
  readonly children: ReactNode;
  readonly width?: string;
  readonly right?: boolean;
  readonly row?: boolean;
  /** `aria-sort`, on the one column the rows are sorted by. */
  readonly sort?: "ascending" | "descending";
}): ReactElement {
  const look = row ? "text-[14px] font-medium text-text" : "text-[12px] font-semibold text-muted";
  return (
    <th
      scope={row ? "row" : "col"}
      {...(sort ? { "aria-sort": sort } : {})}
      className={`${CELL} whitespace-nowrap ${look} ${right ? "text-right" : "text-left"}`}
      style={width ? { width } : undefined}
    >
      {children}
    </th>
  );
}

export function Td({
  children,
  right = false,
}: {
  readonly children: ReactNode;
  readonly right?: boolean;
}): ReactElement {
  return <td className={`${CELL} text-[14px] ${right ? "text-right whitespace-nowrap" : "text-left"}`}>{children}</td>;
}

function NoRows({
  locale,
  span,
  bare,
}: {
  readonly locale: Locale;
  readonly span: number;
  readonly bare: boolean;
}): ReactElement | null {
  if (bare) return null;
  return (
    <tr>
      <td colSpan={span} className={`${CELL} text-[13px] text-muted`}>
        {t(locale, "admin", "usage.noData")}
      </td>
    </tr>
  );
}

/** A table with its header cells and rows; no rows is one muted line across the table (unless `bare`). */
export function DataTable({
  locale,
  head,
  rows,
  bare = false,
}: {
  readonly locale: Locale;
  readonly head: readonly ReactNode[];
  readonly rows: readonly ReactNode[];
  /** No rows draws nothing in the body, not the "No data yet" line (a table whose rows are all left out). */
  readonly bare?: boolean;
}): ReactElement {
  return (
    <div className="-mx-1 overflow-x-auto px-1">
      <table className="w-full border-separate border-spacing-0 overflow-clip max-[640px]:min-w-[560px] [&_tbody_tr:last-child>*]:border-b-0">
        <thead>
          <tr>{head}</tr>
        </thead>
        <tbody>{rows.length === 0 ? <NoRows locale={locale} span={head.length} bare={bare} /> : rows}</tbody>
      </table>
    </div>
  );
}
