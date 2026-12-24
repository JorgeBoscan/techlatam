"use client";

import { type ReactElement, type ReactNode, useState } from "react";

import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import {
  barPercent,
  type CVRow,
  type CvSortKey,
  cvText,
  firstDirection,
  orderRoles,
  scaleToLargest,
  sortSkills,
  vsAverage,
  wholePercent,
} from "./usage-cv-model";
import { percent } from "./usage-format";
import type { SortDirection } from "./usage-model";
import { CardHead, CellValue, ChangeChip, FewerThanK, NOTE, UsageCard } from "./usage-parts";
import { SortButton } from "./usage-sort";
import { DataTable, Td, Th } from "./usage-table";

/** The CV statistics tab's tables (AdminUsage.dc.html, `tabCv`): tailored against untailored, skills, role by seniority. */
const pct = (locale: Locale, rate: number): string => percent(locale, wholePercent(rate));

/** A figure that is not drawn, in muted: "—", with the reason as its title when a row's job figures are hidden. */
function Dash({ title }: { readonly title?: string | undefined }): ReactElement {
  return (
    <span className="text-muted" {...(title ? { title } : {})}>
      —
    </span>
  );
}

const reasonOf = (locale: Locale, row: CVRow): string | undefined =>
  row.hidden_reason ? cvText(locale, `hiddenReason.${row.hidden_reason}`) : undefined;

/** Applied: the count or its chip; "—" with the reason when the row's job figures are hidden by a rule. */
function AppliedCell({ locale, row }: { readonly locale: Locale; readonly row: CVRow }): ReactElement {
  return row.hidden_reason ? <Dash title={reasonOf(locale, row)} /> : <CellValue locale={locale} cell={row.applied} />;
}

/** A rate with its 72 × 8 bar, or "—" when it is hidden. */
function RateCell({
  locale,
  row,
  rate,
  bar = barPercent(rate),
}: {
  readonly locale: Locale;
  readonly row: CVRow;
  readonly rate: number | undefined;
  /** The bar's width in percent when it is not the rate itself (scaled to the largest in its group). */
  readonly bar?: number;
}): ReactElement {
  if (rate === undefined) return <Dash title={reasonOf(locale, row)} />;
  return (
    <div className="flex items-center justify-end gap-2">
      <div aria-hidden="true" className="h-2 w-[72px] rounded-[4px] bg-panel">
        <div className="h-2 rounded-[4px] bg-accent" style={{ width: `${String(bar)}%` }} />
      </div>
      <span className="min-w-11 text-right">{pct(locale, rate)}</span>
    </div>
  );
}

function RowHead({ children }: { readonly children: ReactNode }): ReactElement {
  return <Th row>{children}</Th>;
}

/** The four figure cells every table shares: People, Applied, Interview rate, Offer rate. */
function FigureCells({ locale, row }: { readonly locale: Locale; readonly row: CVRow }): ReactElement {
  return (
    <>
      <Td right>
        <CellValue locale={locale} cell={row.people} />
      </Td>
      <Td right>
        <AppliedCell locale={locale} row={row} />
      </Td>
      <Td right>
        <RateCell locale={locale} row={row} rate={row.interview_rate} />
      </Td>
      <Td right>
        <RateCell locale={locale} row={row} rate={row.offer_rate} />
      </Td>
    </>
  );
}

/** Tailored with techlatam against not tailored: the table under the two bar groups. */
export function TailoredTable({
  locale,
  tailored,
  untailored,
}: {
  readonly locale: Locale;
  readonly tailored: CVRow;
  readonly untailored: CVRow;
}): ReactElement {
  const widths = ["28%", "14%", "14%", "22%", "22%"];
  return (
    <DataTable
      locale={locale}
      head={(["cv", "people", "applied", "interview", "offer"] as const).map((key, i) => (
        <Th key={key} width={widths.at(i) ?? "auto"} right={i > 0}>
          {cvText(locale, `cols.${key}`)}
        </Th>
      ))}
      rows={[
        <tr key="tailored">
          <RowHead>{cvText(locale, "tailored.tailoredRow")}</RowHead>
          <FigureCells locale={locale} row={tailored} />
        </tr>,
        <tr key="untailored">
          <RowHead>{cvText(locale, "tailored.notTailoredRow")}</RowHead>
          <FigureCells locale={locale} row={untailored} />
        </tr>,
      ]}
    />
  );
}

const SKILL_COLUMNS: readonly {
  readonly key: CvSortKey;
  readonly label: "skill" | "people" | "applied" | "interview" | "vsAverage";
  readonly width: string;
}[] = [
  { key: "key", label: "skill", width: "26%" },
  { key: "people", label: "people", width: "14%" },
  { key: "applied", label: "applied", width: "14%" },
  { key: "interview", label: "interview", width: "26%" },
  { key: "vsAverage", label: "vsAverage", width: "20%" },
];

function SkillRow({
  locale,
  row,
  overall,
  bar,
}: {
  readonly locale: Locale;
  readonly row: CVRow;
  readonly overall: number | undefined;
  readonly bar: number;
}): ReactElement {
  const diff = vsAverage(row.interview_rate, overall);
  return (
    <tr>
      <RowHead>{row.key}</RowHead>
      <Td right>
        <CellValue locale={locale} cell={row.people} />
      </Td>
      <Td right>
        <AppliedCell locale={locale} row={row} />
      </Td>
      <Td right>
        <RateCell locale={locale} row={row} rate={row.interview_rate} bar={bar} />
      </Td>
      <Td right>
        {diff === null ? (
          <Dash title={reasonOf(locale, row)} />
        ) : (
          <ChangeChip locale={locale} change={diff} unit="pts" title={cvText(locale, "skills.vsTitle")} />
        )}
      </Td>
    </tr>
  );
}

/** Skills that get interviews: five sortable columns, opening on interview rate, high to low. */
export function SkillsCard({
  locale,
  rows,
  overall,
}: {
  readonly locale: Locale;
  readonly rows: readonly CVRow[];
  readonly overall: number | undefined;
}): ReactElement {
  const [sort, setSort] = useState<{ key: CvSortKey; direction: SortDirection }>({
    key: "interview",
    direction: "desc",
  });
  const pick = (key: CvSortKey): void => {
    setSort((now) =>
      now.key === key
        ? { key, direction: now.direction === "desc" ? "asc" : "desc" }
        : { key, direction: firstDirection(key) },
    );
  };
  const sorted = sortSkills(rows, sort.key, sort.direction, overall);
  const bars = new Map(scaleToLargest(rows.map((r) => r.interview_rate)).map((w, i) => [rows.at(i)?.key, w]));
  return (
    <UsageCard grow="" testId="usage-cv-skills">
      <CardHead
        title={cvText(locale, "skills.title")}
        aside={<p className={NOTE}>{cvText(locale, "skills.subtitle")}</p>}
      />
      <DataTable
        locale={locale}
        bare
        head={SKILL_COLUMNS.map((c) => {
          const active = sort.key === c.key ? sort.direction : null;
          const label = cvText(locale, `cols.${c.label}`);
          const name = cvText(locale, active ? `sort.${active}` : "sort.by", { column: label });
          return (
            <Th
              key={c.key}
              width={c.width}
              right={c.key !== "key"}
              {...(active ? { sort: active === "desc" ? "descending" : "ascending" } : {})}
            >
              <SortButton
                label={label}
                name={name}
                active={active}
                onSort={() => {
                  pick(c.key);
                }}
              />
            </Th>
          );
        })}
        rows={sorted.map((r) => (
          <SkillRow key={r.key} locale={locale} row={r} overall={overall} bar={bars.get(r.key) ?? 0} />
        ))}
      />
    </UsageCard>
  );
}

/** Results by role and seniority: "Family" and a muted " · Level", in the design's order. */
export function RolesCard({
  locale,
  rows,
}: {
  readonly locale: Locale;
  readonly rows: readonly CVRow[];
}): ReactElement {
  const widths = ["30%", "13%", "13%", "22%", "22%"];
  return (
    <UsageCard grow="" testId="usage-cv-roles">
      <CardHead
        title={cvText(locale, "roles.title")}
        aside={<p className={NOTE}>{cvText(locale, "roles.subtitle")}</p>}
      />
      <DataTable
        locale={locale}
        bare
        head={(["role", "people", "applied", "interview", "offer"] as const).map((key, i) => (
          <Th key={key} width={widths.at(i) ?? "auto"} right={i > 0}>
            {cvText(locale, `cols.${key}`)}
          </Th>
        ))}
        rows={orderRoles(locale, rows).map(({ row, label }) => (
          <tr key={row.key}>
            <RowHead>
              {label.family}
              {label.level !== "" && (
                <span className="font-normal text-muted">{cvText(locale, "roles.level", { level: label.level })}</span>
              )}
            </RowHead>
            <FigureCells locale={locale} row={row} />
          </tr>
        ))}
      />
    </UsageCard>
  );
}

/** The footer: the chip, and why groups are hidden. */
export function CvFooter({ locale, k }: { readonly locale: Locale; readonly k: number }): ReactElement {
  return (
    <p className={`${NOTE} flex flex-wrap items-center gap-2`}>
      <FewerThanK locale={locale} k={k} />
      <span>{cvText(locale, "footer", { k: formatNumber(locale, k) })}</span>
    </p>
  );
}
