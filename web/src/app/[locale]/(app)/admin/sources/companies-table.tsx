"use client";

import { type ReactElement, useRef } from "react";

import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { type AdminCompany, isChecking } from "@/lib/queries/admin-companies";

import { CARD } from "../admin-card";
import { LastRunTime } from "../admin-sources";
import { CHIP, sourceName, TD, TH } from "../admin-table";
import { rowActionOf, rowKey } from "./companies-model";
import type { CompanyActions } from "./use-company-actions";
import { useFocusFallback } from "./use-focus-fallback";

/** The sentence sits in the first column: at 390 the table is scrolled to the Action button, so bring it back into view. */
function showInView(el: HTMLElement | null): void {
  // jsdom has no scrollIntoView
  // eslint-disable-next-line @typescript-eslint/no-unnecessary-condition -- absent in jsdom, so the unit tests need the guard
  el?.scrollIntoView?.({ block: "nearest", inline: "start" });
}

const NEUTRAL = `${CHIP} bg-chip font-medium text-muted`;
const ACCENT = `${CHIP} bg-accent-soft font-semibold text-accent-text`;
const WARNING = `${CHIP} bg-warning-soft font-semibold text-warning`;

/**
 * AdminCompanies.dc.html's Status chip: Active neutral (chip, muted, 500), Discovered and Failing `accentSoft` /
 * `accentText` (600). The render draws no Disabled, Checking or Not run chip: Disabled and Checking use the neutral one, a
 * check the queue dropped the Dropped chip of the Sources list (warning tokens), with a line saying so.
 */
function StatusCell({ locale, c }: { readonly locale: Locale; readonly c: AdminCompany }): ReactElement {
  if (isChecking(c)) return <span className={NEUTRAL}>{t(locale, "admin", "companies.status.checking")}</span>;
  if (c.check?.state === "dropped") {
    return (
      <div>
        <span className={WARNING}>{t(locale, "admin", "companies.status.dropped")}</span>
        <span className="mt-1 block min-w-28 text-[12px] text-muted">
          {t(locale, "admin", "companies.droppedNote")}
        </span>
      </div>
    );
  }
  const tone = c.status === "discovered" || c.status === "failing" ? ACCENT : NEUTRAL;
  return <span className={tone}>{t(locale, "admin", `companies.status.${c.status}`)}</span>;
}

/** A blocked label ("Available in 5 h") may wrap, so it never pushes Action out of the card at 1440. */
function actionClass(primary: boolean, blocked: boolean): string {
  const base = primary ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON;
  return blocked ? `${base} max-w-28 whitespace-normal text-center leading-tight` : base;
}

/** One action per row: outline (40 px drawn, 44 built), Activate of a Discovered row accent; blocked is `aria-disabled`. */
function ActionCell({
  locale,
  c,
  now,
  actions,
}: {
  readonly locale: Locale;
  readonly c: AdminCompany;
  readonly now: string;
  readonly actions: CompanyActions;
}): ReactElement | null {
  const action = rowActionOf(locale, c, now);
  const key = rowKey(c);
  if (action.kind === "none" || actions.errors.get(key)?.final) return null;
  const busy = actions.pendingKey !== undefined;
  const blocked = action.blocked !== undefined;
  const label = t(locale, "admin", `companies.action.${action.action}`);
  return (
    <button
      type="button"
      aria-disabled={blocked || busy}
      aria-busy={actions.pendingKey === key || undefined}
      aria-label={
        action.blocked
          ? `${c.name}: ${action.blocked}`
          : t(locale, "admin", `companies.action.${action.action}Label`, { company: c.name })
      }
      aria-describedby={actions.errors.has(key) ? `err-${key}` : undefined}
      onClick={() => {
        if (!blocked && !busy) actions.run(action.action, c);
      }}
      className={actionClass(c.status === "discovered", blocked)}
    >
      {action.blocked ?? label}
    </button>
  );
}

/** v1-58: below 641 px the Board id moves under the company name (the table did not fit Status in 390 px). */
const BOARD_PHONE_HIDDEN = "max-[640px]:hidden";

function CompanyRow({
  locale,
  c,
  now,
  actions,
}: {
  readonly locale: Locale;
  readonly c: AdminCompany;
  readonly now: string;
  readonly actions: CompanyActions;
}): ReactElement {
  const error = actions.errors.get(rowKey(c))?.message;
  return (
    <tr>
      <td className={TD}>
        {c.name}
        {c.pending ? (
          <span className="block text-[12px] text-muted">{t(locale, "admin", "companies.pendingRow")}</span>
        ) : null}
        {/* v1-58: below 641 px the Board column is hidden and its id sits here, in the pending line's muted 12 px. */}
        <span className="block text-[12px] text-muted [overflow-wrap:anywhere] min-[641px]:hidden">{c.board}</span>
        {error ? (
          <p
            id={`err-${rowKey(c)}`}
            ref={showInView}
            role="alert"
            className="m-0 mt-1 min-w-44 max-w-[260px] text-[13px] leading-[1.4] text-danger min-[641px]:w-0 min-[641px]:min-w-full min-[641px]:max-w-none"
          >
            {error}
          </p>
        ) : null}
      </td>
      <td className={TD}>{sourceName(c.source)}</td>
      {/* At 1440 the Board id may wrap sooner (80 px): a Last OK date with wide digits ("Dec 20, 2026, 12:32 AM") no longer pushes the table 1 px past its card. */}
      <td className={`${TD} ${BOARD_PHONE_HIDDEN} min-w-24 min-[1200px]:min-w-20 [overflow-wrap:anywhere]`}>
        {c.board}
      </td>
      <td className={TD}>
        <StatusCell locale={locale} c={c} />
      </td>
      <td className={TD}>
        {c.last_ok_at ? <LastRunTime locale={locale} at={c.last_ok_at} now={now} /> : t(locale, "admin", "users.none")}
      </td>
      <td className={`${TD} whitespace-nowrap`}>
        {typeof c.jobs_latam !== "number" || typeof c.jobs_total !== "number"
          ? t(locale, "admin", "users.none")
          : `${formatNumber(locale, c.jobs_latam)} / ${formatNumber(locale, c.jobs_total)}`}
      </td>
      <td className={TD}>
        <ActionCell locale={locale} c={c} now={now} actions={actions} />
      </td>
    </tr>
  );
}

const COLUMNS = ["company", "source", "board", "status", "lastOk", "jobs", "action"] as const;

/**
 * AdminCompanies.dc.html line 46: one card, the table inside it scrolling sideways at 390 px (the page never does), the
 * header row 13 px muted, cells 10 / 12 px at 14 px. A poll that replaces the row holding focus hands it to the card.
 */
export function CompaniesTable({
  locale,
  rows,
  empty,
  now,
  actions,
}: {
  readonly locale: Locale;
  readonly rows: readonly AdminCompany[];
  /** What the card says in place of the table when there is no row to show. */
  readonly empty: string;
  readonly now: string;
  readonly actions: CompanyActions;
}): ReactElement {
  const card = useRef<HTMLDivElement>(null);
  const focus = useFocusFallback(card);
  return (
    <div
      ref={card}
      tabIndex={-1}
      className={`${CARD} focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text`}
      {...focus}
    >
      {rows.length === 0 ? (
        <p className="m-0 text-[14px] text-muted">{empty}</p>
      ) : (
        <div className="relative overflow-x-auto">
          <table className="w-full border-collapse" aria-label={t(locale, "admin", "companies.table.label")}>
            <thead>
              <tr className="text-left text-[13px] text-muted">
                {COLUMNS.map((column) => (
                  <th
                    key={column}
                    scope="col"
                    className={`${TH} whitespace-nowrap ${column === "board" ? BOARD_PHONE_HIDDEN : ""}`}
                  >
                    {t(locale, "admin", `companies.table.${column}`)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((c) => (
                <CompanyRow key={rowKey(c)} locale={locale} c={c} now={now} actions={actions} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
