import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { dayLabel, percent } from "./usage-format";
import {
  type FunnelKey,
  type FunnelRow,
  funnelRows,
  isHidden,
  retentionCell,
  retentionStrength,
  type UsageProduct,
} from "./usage-model";
import { CardHead, CellValue, FewerThanK, NOTE, UsageCard } from "./usage-parts";
import { DataTable, Td, Th } from "./usage-table";

/** The sign-up funnel, its weekly table and retention (AdminUsage.dc.html `tabProduct`). */
const OF: Readonly<Record<Exclude<FunnelKey, "signed_up">, "ofSignups" | "ofOnboarded" | "ofSaved">> = {
  onboarded: "ofSignups",
  first_saved: "ofOnboarded",
  first_applied: "ofSaved",
  first_mcp: "ofSignups",
};

const sharePercent = (locale: Locale, share: number): string => percent(locale, Math.round(share * 100));

function FunnelBar({ locale, row }: { readonly locale: Locale; readonly row: FunnelRow }): ReactElement {
  const of = row.key === "signed_up" || row.pct === null ? null : OF[row.key];
  return (
    <div
      className={`flex flex-wrap items-center gap-x-3 gap-y-1 text-[14px]${row.key === "first_mcp" ? " border-t border-dashed border-border pt-2.5" : ""}`}
    >
      <span className="flex-[0_0_170px] font-medium">{t(locale, "admin", `usage.product.funnel.${row.key}`)}</span>
      <div className="h-[22px] flex-[1_1_200px] rounded-md bg-panel">
        <div
          className={`h-[22px] rounded-md ${row.key === "first_mcp" ? "bg-muted" : "bg-accent"}`}
          style={{ width: `${String(Math.round((row.bar ?? 0) * 100))}%` }}
        />
      </div>
      <span className="flex-[0_0_150px] text-right whitespace-nowrap">
        {isHidden(row.cell) ? (
          <FewerThanK locale={locale} k={row.cell.lt} />
        ) : (
          <>
            <strong>
              <CellValue locale={locale} cell={row.cell} />
            </strong>{" "}
            <span className="text-[13px] text-muted">
              {of === null
                ? ""
                : t(locale, "admin", `usage.product.funnel.${of}`, { pct: sharePercent(locale, row.pct ?? 0) })}
            </span>
          </>
        )}
      </span>
    </div>
  );
}

function WeekCell({ locale, row }: { readonly locale: Locale; readonly row: FunnelRow }): ReactElement {
  if (isHidden(row.cell)) return <FewerThanK locale={locale} k={row.cell.lt} />;
  return (
    <div className="flex flex-col items-end">
      <span>
        <CellValue locale={locale} cell={row.cell} />
      </span>
      {row.pct !== null && row.key !== "signed_up" && (
        <span className="text-[12px] text-muted">{sharePercent(locale, row.pct)}</span>
      )}
    </div>
  );
}

function WeeksTable({ locale, data }: { readonly locale: Locale; readonly data: UsageProduct }): ReactElement {
  const head = ["week", "signedUp", "onboarded", "saved", "applied", "mcp"] as const;
  const widths = ["24%", "14%", "16%", "16%", "14%", "16%"];
  return (
    <DataTable
      locale={locale}
      head={head.map((h, i) => (
        <Th key={h} width={widths.at(i) ?? "auto"} right={i > 0}>
          {t(locale, "admin", `usage.product.weeks.${h}`)}
        </Th>
      ))}
      rows={data.funnel.map((w) => {
        const rows = funnelRows(w);
        return (
          <tr key={w.week_start}>
            <Th row>{t(locale, "admin", "usage.product.weeks.weekOf", { date: dayLabel(locale, w.week_start) })}</Th>
            {rows.map((r) => (
              <Td key={r.key} right>
                {r.key === "signed_up" ? (
                  <CellValue locale={locale} cell={r.cell} />
                ) : (
                  <WeekCell locale={locale} row={r} />
                )}
              </Td>
            ))}
          </tr>
        );
      })}
    />
  );
}

export function FunnelCard({ locale, data }: { readonly locale: Locale; readonly data: UsageProduct }): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_100%]" testId="usage-funnel">
      <CardHead
        title={t(locale, "admin", "usage.product.funnel.title")}
        aside={<p className={NOTE}>{t(locale, "admin", "usage.product.funnel.subtitle")}</p>}
      />
      <div className="flex flex-col gap-2.5">
        {funnelRows(data.funnel_totals).map((row) => (
          <FunnelBar key={row.key} locale={locale} row={row} />
        ))}
      </div>
      <h3 className="m-0 mt-2 text-[14px] font-semibold">{t(locale, "admin", "usage.product.weeks.title")}</h3>
      <WeeksTable locale={locale} data={data} />
    </UsageCard>
  );
}

function RetentionPill({
  locale,
  size,
  week,
  first,
}: {
  readonly locale: Locale;
  readonly size: UsageProduct["retention"][number]["size"];
  readonly week: UsageProduct["retention"][number]["w1"];
  readonly first: boolean;
}): ReactElement {
  const cell = retentionCell(size, week, first);
  if (cell.kind === "hidden") return <FewerThanK locale={locale} k={cell.lt} />;
  if (cell.kind === "none") return <span className="text-muted">—</span>;
  return (
    <span className="relative inline-flex min-w-14 justify-center rounded-md px-2 py-1 font-semibold text-text">
      <span
        aria-hidden="true"
        className="absolute inset-0 rounded-md bg-accent"
        style={{ opacity: retentionStrength(cell.share) }}
      />
      <span className="relative">{sharePercent(locale, cell.share)}</span>
    </span>
  );
}

const WEEKS = ["w1", "w2", "w4", "w8"] as const;
type Week = (typeof WEEKS)[number];

function weekOf(r: UsageProduct["retention"][number], w: Week): UsageProduct["retention"][number]["w1"] {
  switch (w) {
    case "w1":
      return r.w1;
    case "w2":
      return r.w2;
    case "w4":
      return r.w4;
    case "w8":
      return r.w8;
  }
}

export function RetentionCard({
  locale,
  data,
}: {
  readonly locale: Locale;
  readonly data: UsageProduct;
}): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_100%]" testId="usage-retention">
      <CardHead
        title={t(locale, "admin", "usage.product.retention.title")}
        aside={<p className={NOTE}>{t(locale, "admin", "usage.product.retention.subtitle")}</p>}
      />
      <DataTable
        locale={locale}
        head={[
          <Th key="w" width="28%">
            {t(locale, "admin", "usage.product.retention.week")}
          </Th>,
          <Th key="u" width="12%" right>
            {t(locale, "admin", "usage.product.retention.users")}
          </Th>,
          ...WEEKS.map((w) => (
            <Th key={w} width="15%">
              {t(locale, "admin", `usage.product.retention.${w}`)}
            </Th>
          )),
        ]}
        rows={data.retention.map((r) => (
          <tr key={r.week_start}>
            <Th row>{t(locale, "admin", "usage.product.weeks.weekOf", { date: dayLabel(locale, r.week_start) })}</Th>
            <Td right>
              <CellValue locale={locale} cell={r.size} />
            </Td>
            {WEEKS.map((w) => (
              <Td key={w}>
                <RetentionPill locale={locale} size={r.size} week={weekOf(r, w)} first={w === "w1"} />
              </Td>
            ))}
          </tr>
        ))}
      />
    </UsageCard>
  );
}
